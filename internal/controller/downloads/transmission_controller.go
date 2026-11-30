package downloads

import (
	"context"
	"encoding/json"

	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	api "github.com/kyleseneker/arrchitect/api/downloads/v1alpha1"
	transmission "github.com/kyleseneker/arrchitect/internal/client/transmission"
	"github.com/kyleseneker/arrchitect/internal/controller/reconciler"
	"github.com/kyleseneker/arrchitect/internal/engine"
	"github.com/kyleseneker/arrchitect/internal/failure"
	"github.com/kyleseneker/arrchitect/internal/jsondiff"
	"github.com/kyleseneker/arrchitect/internal/secrets"
)

// TransmissionReconciler manages Transmission session settings.
type TransmissionReconciler struct {
	client.Client
	APIReader client.Reader
	Recorder  events.EventRecorder
}

// +kubebuilder:rbac:groups=arrchitect.dev,resources=transmissions,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=arrchitect.dev,resources=transmissions/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=arrchitect.dev,resources=transmissions/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch

func (r *TransmissionReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	return r.integration().Reconcile(ctx, r.Client, r.APIReader, r.Recorder, req)
}

func (r *TransmissionReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return r.integration().SetupWithManager(mgr, nil, r)
}

func (r *TransmissionReconciler) integration() reconciler.Integration[*api.Transmission, *transmission.Client] {
	return reconciler.Integration[*api.Transmission, *transmission.Client]{
		App: "transmission", New: func() *api.Transmission { return &api.Transmission{} },
		NewList: func() client.ObjectList { return &api.TransmissionList{} }, Connect: r.connect, Sync: syncTransmission,
	}
}

func (r *TransmissionReconciler) connect(ctx context.Context, obj *api.Transmission) (*transmission.Client, error) {
	conn := obj.Spec.Connection
	if !transmission.ValidURL(conn.URL) {
		return nil, failure.InvalidConfig.Errorf("Transmission needs an HTTP(S) RPC base URL without credentials, a query or a fragment")
	}
	var username, password string
	if conn.UsernameSecretRef != nil || conn.PasswordSecretRef != nil {
		if conn.UsernameSecretRef == nil || conn.PasswordSecretRef == nil {
			return nil, failure.InvalidConfig.Errorf("Transmission needs both usernameSecretRef and passwordSecretRef")
		}
		var err error
		username, err = secrets.ResolveSecretKeyRef(ctx, r.Client, obj.Namespace, *conn.UsernameSecretRef)
		if err != nil {
			return nil, err
		}
		password, err = secrets.ResolveSecretKeyRef(ctx, r.Client, obj.Namespace, *conn.PasswordSecretRef)
		if err != nil {
			return nil, err
		}
	}
	hc, err := reconciler.Dial(ctx, r.Client, obj.Namespace, reconciler.Endpoint{App: "transmission", URL: conn.URL, TLS: conn.TLS, Options: transmission.HTTPOptions()})
	if err != nil {
		return nil, err
	}
	return transmission.NewClient(hc, username, password), nil
}

func syncTransmission(ctx context.Context, tc *transmission.Client, obj *api.Transmission, pass *engine.Pass) []error {
	live, err := tc.GetSettings(ctx)
	if err != nil {
		return []error{err}
	}
	if obj.Spec.Settings == nil {
		return nil
	}
	encoded, err := json.Marshal(obj.Spec.Settings)
	if err != nil {
		return []error{err}
	}
	var declared map[string]any
	if err := json.Unmarshal(encoded, &declared); err != nil {
		return []error{err}
	}
	before, next := map[string]any{}, map[string]any{}
	for key, value := range declared {
		old, ok := live[key]
		if !ok {
			return []error{failure.InvalidConfig.Errorf("Transmission does not report session setting %s", key)}
		}
		if !jsondiff.Equal(old, value) {
			before[key], next[key] = old, value
		}
	}
	if len(next) == 0 {
		return nil
	}
	change := engine.Describe("settings", "session", engine.Update, before, next, false)
	if err := pass.ApplyChange(change, func() error { return tc.SetSettings(ctx, next) }); err != nil {
		return []error{err}
	}
	pass.Synced("settings(session)")
	return nil
}
