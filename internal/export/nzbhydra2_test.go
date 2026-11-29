package export

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	indexersv1alpha1 "github.com/kyleseneker/arrchitect/api/indexers/v1alpha1"
)

func TestExportNZBHydra2(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/hydra/internalapi/config", r.URL.Path)
		username, password, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "admin", username)
		assert.Equal(t, "dummy-password", password)
		_, _ = fmt.Fprint(w, `{
			"main":{"apiKey":"hydra-api-key"},"auth":{},"categoriesConfig":{},"downloading":{},"notificationConfig":{},
			"emby":{},"externalTools":{},"genericStorage":{},"searching":{"timeout":30,"ignorePassworded":false},
			"indexers":[
			  {"name":"upstream","host":"https://indexer.example.com","searchModuleType":"NEWZNAB","state":"DISABLED_SYSTEM","apiKey":"***UNCHANGED***","password":"upstream-secret"},
			  {"name":"unsupported","searchModuleType":"BUILT_IN"}
			]}`)
	}))
	t.Cleanup(srv.Close)

	res, err := Run(t.Context(), Options{App: "nzbhydra2", URL: srv.URL + "/hydra", Username: "admin", Password: "dummy-password"})
	require.NoError(t, err)
	obj, ok := res.Config.(*indexersv1alpha1.NZBHydra2)
	require.True(t, ok)
	assert.Equal(t, "observe", obj.Spec.Reconcile.DriftPolicy)
	assert.Equal(t, int32(30), obj.Spec.Searching.Timeout)
	assert.Equal(t, new(false), obj.Spec.Searching.IgnorePassworded)
	require.Len(t, obj.Spec.Indexers, 1)
	assert.Empty(t, obj.Spec.Indexers[0].State)
	assert.Equal(t, "indexer-upstream-api-key", obj.Spec.Indexers[0].APIKeySecretRef.Key)
	assert.Equal(t, []string{"indexer-upstream-api-key"}, res.Unfilled)
	assert.Equal(t, map[string]string{"username": "admin", "password": "dummy-password"}, res.Secret.StringData)
	yaml, err := res.ConfigYAML()
	require.NoError(t, err)
	for _, secret := range []string{"dummy-password", "hydra-api-key", "upstream-secret", "UNCHANGED"} {
		assert.NotContains(t, string(yaml), secret)
	}
}
