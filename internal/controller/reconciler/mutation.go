package reconciler

import (
	"context"
	"encoding/json"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/kyleseneker/arrchitect/internal/engine"
)

func mutationReporter(ctx context.Context, recorder events.EventRecorder, obj ConfigResource) func(engine.Mutation) {
	resource := obj.GetNamespace() + "/" + obj.GetName()
	generation := obj.GetGeneration()
	return func(m engine.Mutation) {
		log.FromContext(ctx).Info("Application configuration changed", "resource", resource,
			"operation", m.Operation, "changedPaths", m.ChangedPaths, "generation", generation)
		if recorder != nil {
			note, _ := json.Marshal(struct {
				Operation    string   `json:"operation"`
				ChangedPaths []string `json:"changedPaths,omitempty"`
				Generation   int64    `json:"generation"`
			}{m.Operation, m.ChangedPaths, generation})
			recorder.Eventf(obj, nil, corev1.EventTypeNormal, "AppConfigurationChanged", "Apply", "%s", note)
		}
	}
}
