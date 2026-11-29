package indexers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	commonv1alpha1 "github.com/kyleseneker/arrchitect/api/common/v1alpha1"
	indexersv1alpha1 "github.com/kyleseneker/arrchitect/api/indexers/v1alpha1"
	hydraclient "github.com/kyleseneker/arrchitect/internal/client/nzbhydra2"
	"github.com/kyleseneker/arrchitect/internal/engine"
	"github.com/kyleseneker/arrchitect/internal/failure"
	"github.com/kyleseneker/arrchitect/internal/secrets"
	"github.com/kyleseneker/arrchitect/internal/testnet"
)

func TestHydraReconcileBatch(t *testing.T) {
	var mu sync.Mutex
	var live map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(`{
	"main":{"apiKey":"***UNCHANGED***"},"auth":{},"categoriesConfig":{},"downloading":{},"notificationConfig":{},
	"emby":{},"externalTools":{},"genericStorage":{},"searching":{"timeout":20,"ignorePassworded":true,"userAgent":"unchanged"},
	"indexers":[
	  {"name":"manual","id":"keep-id","apiKey":"***UNCHANGED***","other":42},
	  {"name":"adopt","id":"adopt-id","host":"https://adopt.example.com","searchModuleType":"NEWZNAB","apiKey":"***UNCHANGED***","score":7}
	]}`), &live))
	var puts []map[string]json.RawMessage
	srv := testnet.Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		assert.Equal(t, "/internalapi/config", r.URL.Path)
		user, pass, _ := r.BasicAuth()
		assert.Equal(t, "admin", user)
		assert.Equal(t, "dummy-admin-password", pass)
		if r.Method == http.MethodGet {
			http.SetCookie(w, &http.Cookie{Name: "HYDRA-XSRF-TOKEN", Value: "test-token", Path: "/"})
			assert.NoError(t, json.NewEncoder(w).Encode(live))
			return
		}
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "test-token", r.Header.Get("X-XSRF-TOKEN"))
		var sent map[string]json.RawMessage
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
		puts = append(puts, sent)
		var indexers []map[string]json.RawMessage
		assert.NoError(t, json.Unmarshal(sent["indexers"], &indexers))
		for _, entry := range indexers {
			if entry["apiKey"] != nil {
				entry["apiKey"], _ = json.Marshal(hydraclient.Unchanged)
			}
		}
		live["indexers"], _ = json.Marshal(indexers)
		live["searching"] = sent["searching"]
		_, _ = fmt.Fprint(w, `{"ok":true}`)
	}))
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	meta := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Name: name, Namespace: "media"} }
	secret := &corev1.Secret{ObjectMeta: meta("hydra-credentials"), Data: map[string][]byte{
		"username": []byte("admin"), "password": []byte("dummy-admin-password"), "indexer-key": []byte("first-key"),
	}}
	kc := fake.NewClientBuilder().WithScheme(scheme).WithObjects(secret).Build()
	r := &NZBHydra2Reconciler{Client: kc}
	ref := func(key string) commonv1alpha1.SecretKeyRef {
		return commonv1alpha1.SecretKeyRef{Name: secret.Name, Key: key}
	}
	obj := &indexersv1alpha1.NZBHydra2{ObjectMeta: meta("hydra"), Spec: indexersv1alpha1.NZBHydra2Spec{
		Connection: indexersv1alpha1.NZBHydra2Connection{URL: srv.URL, BasicAuth: indexersv1alpha1.NZBHydra2BasicAuth{
			UsernameSecretRef: ref("username"), PasswordSecretRef: ref("password"),
		}},
		Searching: &indexersv1alpha1.NZBHydra2Searching{Timeout: 30, IgnorePassworded: new(false)},
		Indexers: []indexersv1alpha1.NZBHydra2Indexer{
			{Name: "adopt", Host: "https://adopt.example.com/", SearchModuleType: "NEWZNAB", Score: new(int32(0))},
			{Name: "add", Host: "https://add.example.com", SearchModuleType: "TORZNAB", APIKeySecretRef: new(ref("indexer-key"))},
		},
	}}
	owner := t.Name()
	t.Cleanup(func() { secrets.ForgetSecrets(owner) })
	run := func(observe bool) (*engine.Pass, []error) {
		t.Helper()
		hc, err := r.connect(t.Context(), obj)
		require.NoError(t, err)
		pass := engine.NewPass("nzbhydra2", owner, engine.SyncPolicy{Observe: observe}, nil)
		return pass, r.sync(t.Context(), hc, obj, pass)
	}
	writes := func() []map[string]json.RawMessage {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]json.RawMessage(nil), puts...)
	}

	pass, errs := run(true)
	require.Empty(t, errs)
	assert.Equal(t, []string{"searching(global)", "indexers(adopt)", "indexers(add)"}, pass.Drift())
	assert.Empty(t, writes())

	_, errs = run(false)
	require.Empty(t, errs)
	sent := writes()
	require.Len(t, sent, 1)
	assert.JSONEq(t, `{"timeout":30,"ignorePassworded":false,"userAgent":"unchanged"}`, string(sent[0]["searching"]))
	assert.JSONEq(t, `[
	  {"name":"manual","id":"keep-id","apiKey":"***UNCHANGED***","other":42},
	  {"name":"adopt","id":"adopt-id","host":"https://adopt.example.com","searchModuleType":"NEWZNAB","apiKey":"***UNCHANGED***","score":0},
	  {"name":"add","host":"https://add.example.com","searchModuleType":"TORZNAB","apiKey":"first-key"}
	]`, string(sent[0]["indexers"]))

	_, errs = run(false)
	require.Empty(t, errs)
	assert.Len(t, writes(), 1, "reconciling the same settings should not write")

	secret.Data["indexer-key"] = []byte("next-key")
	require.NoError(t, kc.Update(t.Context(), secret))
	_, errs = run(false)
	require.Empty(t, errs)
	sent = writes()
	require.Len(t, sent, 2)
	assert.Contains(t, string(sent[1]["indexers"]), `"apiKey":"next-key"`)

	obj.Spec.Indexers[1].APIKeySecretRef = new(ref("missing"))
	obj.Spec.Searching.Timeout = 31
	_, errs = run(false)
	require.Len(t, errs, 1)
	assert.Equal(t, failure.SecretNotFound, failure.KindOf(errs[0]))
	sent = writes()
	require.Len(t, sent, 3)
	assert.Contains(t, string(sent[2]["searching"]), `"timeout":31`)
	assert.NotContains(t, string(sent[2]["indexers"]), "next-key")

	obj.Spec.Indexers[0].Host = "https://different.example.com"
	_, errs = run(false)
	require.Len(t, errs, 1)
	assert.Equal(t, failure.InvalidConfig, failure.KindOf(errs[0]))
	assert.Len(t, writes(), 3, "repointing an existing indexer must not send stored credentials to a new host")
}
