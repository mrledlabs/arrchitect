package indexers

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	indexersv1alpha1 "github.com/kyleseneker/arrchitect/api/indexers/v1alpha1"
	hydraclient "github.com/kyleseneker/arrchitect/internal/client/nzbhydra2"
	"github.com/kyleseneker/arrchitect/internal/controller/reconciler"
	"github.com/kyleseneker/arrchitect/internal/engine"
	"github.com/kyleseneker/arrchitect/internal/failure"
	"github.com/kyleseneker/arrchitect/internal/secrets"
)

// NZBHydra2Reconciler reconciles an NZBHydra2 object.
type NZBHydra2Reconciler struct {
	client.Client
	APIReader client.Reader
	Recorder  events.EventRecorder
}

// +kubebuilder:rbac:groups=arrchitect.dev,resources=nzbhydra2s,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=arrchitect.dev,resources=nzbhydra2s/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=arrchitect.dev,resources=nzbhydra2s/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch

func (r *NZBHydra2Reconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	return r.integration().Reconcile(ctx, r.Client, r.APIReader, r.Recorder, req)
}

func (r *NZBHydra2Reconciler) SetupWithManager(mgr ctrl.Manager) error {
	return r.integration().SetupWithManager(mgr, nil, r)
}

func (r *NZBHydra2Reconciler) integration() reconciler.Integration[*indexersv1alpha1.NZBHydra2, *hydraclient.Client] {
	return reconciler.Integration[*indexersv1alpha1.NZBHydra2, *hydraclient.Client]{
		App:     "nzbhydra2",
		New:     func() *indexersv1alpha1.NZBHydra2 { return &indexersv1alpha1.NZBHydra2{} },
		NewList: func() client.ObjectList { return &indexersv1alpha1.NZBHydra2List{} },
		Connect: r.connect,
		Sync:    r.sync,
	}
}

func (r *NZBHydra2Reconciler) connect(ctx context.Context, obj *indexersv1alpha1.NZBHydra2) (*hydraclient.Client, error) {
	conn := obj.Spec.Connection
	if !hydraclient.ValidBaseURL(conn.URL) {
		return nil, failure.InvalidConfig.Errorf("NZBHydra2 admin URL must be an HTTP(S) URL without credentials, query parameters or a fragment")
	}
	opts := hydraclient.HTTPOptions()
	if auth := conn.BasicAuth; auth != (indexersv1alpha1.NZBHydra2BasicAuth{}) {
		username, err := secrets.ResolveSecretKeyRef(ctx, r.Client, obj.Namespace, auth.UsernameSecretRef)
		if err != nil {
			return nil, err
		}
		password, err := secrets.ResolveSecretKeyRef(ctx, r.Client, obj.Namespace, auth.PasswordSecretRef)
		if err != nil {
			return nil, err
		}
		opts = append(opts, hydraclient.BasicAuth(username, password))
	}
	hc, err := reconciler.Dial(ctx, r.Client, obj.Namespace, reconciler.Endpoint{
		App: "nzbhydra2", URL: conn.URL, TLS: conn.TLS, Options: opts,
	})
	if err != nil {
		return nil, err
	}
	return hydraclient.NewClient(hc), nil
}

func (r *NZBHydra2Reconciler) sync(ctx context.Context, hc *hydraclient.Client, obj *indexersv1alpha1.NZBHydra2, pass *engine.Pass) []error {
	cfg, err := hc.GetConfig(ctx)
	if err != nil {
		return []error{err}
	}
	var errs []error
	var changes []engine.Change
	if obj.Spec.Searching != nil {
		updated, changed, err := overlayHydra(cfg.Searching, obj.Spec.Searching)
		if err != nil {
			errs = append(errs, fmt.Errorf("searching: %w", err))
		} else if changed {
			changes = append(changes, describeHydra("searching", "global", engine.Update, cfg.Searching, updated))
			cfg.Searching = updated
		}
	}
	digests := map[string]string{}
	if len(obj.Spec.Indexers) != 0 {
		indexers, indexerChanges, indexerDigests, err := r.buildHydraIndexers(ctx, obj, pass, cfg.Indexers)
		if err != nil {
			errs = append(errs, fmt.Errorf("indexers: %w", err))
		} else {
			cfg.Indexers, digests = indexers, indexerDigests
			changes = append(changes, indexerChanges...)
		}
	}
	if err := pass.ApplyBatch(changes, func() error {
		if err := hc.SaveConfig(ctx, cfg); err != nil {
			return err
		}
		for key, digest := range digests {
			pass.RecordSecrets(key, digest)
		}
		for _, change := range changes {
			pass.Synced(change.Kind + "(" + change.Name + ")")
		}
		return nil
	}); err != nil {
		errs = append(errs, fmt.Errorf("config: %w", err))
	}
	return errs
}

func (r *NZBHydra2Reconciler) buildHydraIndexers(ctx context.Context, obj *indexersv1alpha1.NZBHydra2, pass *engine.Pass, current []map[string]json.RawMessage) ([]map[string]json.RawMessage, []engine.Change, map[string]string, error) {
	indexers := append(make([]map[string]json.RawMessage, 0, len(current)+len(obj.Spec.Indexers)), current...)
	positions := make(map[string]int, len(indexers))
	for i, entry := range indexers {
		name := hydraString(entry["name"])
		if _, duplicate := positions[name]; name == "" || duplicate {
			return nil, nil, nil, failure.InvalidConfig.Errorf("NZBHydra2 returned indexers with missing or duplicate names")
		}
		positions[name] = i
	}
	var changes []engine.Change
	digests := map[string]string{}
	for _, desired := range obj.Spec.Indexers {
		var live map[string]json.RawMessage
		pos, exists := positions[desired.Name]
		if exists {
			live = indexers[pos]
		}
		updated, changed, digest, err := r.buildHydraIndexer(ctx, obj.Namespace, pass, live, desired)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("%q: %w", desired.Name, err)
		}
		if !changed {
			continue
		}
		operation := engine.Update
		if exists {
			indexers[pos] = updated
		} else {
			operation = engine.Create
			indexers = append(indexers, updated)
		}
		digests[hydraIndexerKey(desired.Name)] = digest
		changes = append(changes, describeHydra("indexers", desired.Name, operation, live, updated))
	}
	return indexers, changes, digests, nil
}

func (r *NZBHydra2Reconciler) buildHydraIndexer(ctx context.Context, namespace string, pass *engine.Pass, live map[string]json.RawMessage, desired indexersv1alpha1.NZBHydra2Indexer) (map[string]json.RawMessage, bool, string, error) {
	if !hydraclient.ValidBaseURL(desired.Host) {
		return nil, false, "", failure.InvalidConfig.Errorf("NZBHydra2 indexer host must be an HTTP(S) URL without credentials, query parameters or a fragment")
	}
	if live != nil {
		// Repointing an existing record could send its stored credentials to a new host.
		host, module := hydraString(live["host"]), hydraString(live["searchModuleType"])
		if strings.TrimRight(host, "/") != strings.TrimRight(desired.Host, "/") || module != desired.SearchModuleType {
			return nil, false, "", failure.InvalidConfig.Errorf("NZBHydra2 indexer host and searchModuleType cannot change; use a new name")
		}
		desired.Host = host
	}
	ref := desired.APIKeySecretRef
	desired.APIKeySecretRef = nil
	updated, changed, err := overlayHydra(live, desired)
	if err != nil || ref == nil {
		return updated, changed, "", err
	}
	key, err := secrets.ResolveSecretKeyRef(ctx, r.Client, namespace, *ref)
	if err != nil {
		return nil, false, "", err
	}
	if key == hydraclient.Unchanged {
		return nil, false, "", failure.InvalidConfig.Errorf("NZBHydra2 indexer API key must not be the unchanged marker")
	}
	digest := secrets.Digest([]string{key})
	currentKey := hydraString(live["apiKey"])
	keyChanged := currentKey != key
	if currentKey == hydraclient.Unchanged {
		keyChanged = pass.SecretsDiffer(hydraIndexerKey(desired.Name), digest)
	}
	if keyChanged {
		updated["apiKey"], _ = json.Marshal(key)
	}
	return updated, changed || keyChanged, digest, nil
}

func describeHydra(section, item, operation string, before, after map[string]json.RawMessage) engine.Change {
	decode := func(raw map[string]json.RawMessage) map[string]any {
		out := make(map[string]any, len(raw))
		for field, value := range raw {
			var decoded any
			if json.Unmarshal(value, &decoded) == nil {
				out[field] = decoded
			}
		}
		return out
	}
	return engine.Describe(section, item, operation, decode(before), decode(after), true)
}

func hydraIndexerKey(name string) string { return "indexers/" + name }

func hydraString(raw json.RawMessage) string {
	var out string
	_ = json.Unmarshal(raw, &out)
	return out
}

func overlayHydra(live map[string]json.RawMessage, desired any) (map[string]json.RawMessage, bool, error) {
	encoded, err := json.Marshal(desired)
	if err != nil {
		return nil, false, err
	}
	var patch map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &patch); err != nil {
		return nil, false, err
	}
	out := make(map[string]json.RawMessage, len(live)+len(patch))
	maps.Copy(out, live)
	var changed bool
	for k, raw := range patch {
		var old, next any
		if json.Unmarshal(live[k], &old) != nil || json.Unmarshal(raw, &next) != nil || !reflect.DeepEqual(old, next) {
			out[k] = raw
			changed = true
		}
	}
	return out, changed, nil
}
