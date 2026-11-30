package engine

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	common "github.com/kyleseneker/arrchitect/api/common/v1alpha1"
)

func TestChangePlanAndSuccessfulMutation(t *testing.T) {
	fields := func(category, password, unknown string) []any {
		return []any{
			map[string]any{"name": "category", "value": category},
			map[string]any{"name": "password", "value": password},
			map[string]any{"name": "credential-in-field-name", "value": unknown},
		}
	}
	before := map[string]any{"fields": fields("music", "********", "prior-secret")}
	after := map[string]any{"fields": fields("Music", "dummy-password", "next-secret")}
	change := Describe("downloadClients", "Transmission", Update, before, after, true)
	var mutations []Mutation
	w := Writes{Observe: true, OnMutation: func(m Mutation) { mutations = append(mutations, m) }}
	require.NoError(t, w.ApplyChange(change, func() error { return errors.New("must not write") }))
	plan, truncated := w.Differences()
	assert.False(t, truncated)
	assert.ElementsMatch(t, []common.Difference{
		{Section: "downloadClients", Item: "Transmission", Operation: Update, Path: "category", Current: `"music"`, Desired: `"Music"`},
		{Section: "downloadClients", Item: "Transmission", Operation: Update, Path: "password", Sensitive: new(true)},
		{Section: "downloadClients", Item: "Transmission", Operation: Update, Sensitive: new(true)},
	}, plan)
	assert.Empty(t, mutations)
	w.Observe = false
	require.Error(t, w.ApplyChange(change, func() error { return errors.New("write failed") }))
	assert.Empty(t, mutations)
	require.NoError(t, w.ApplyChange(change, func() error { return nil }))
	assert.Equal(t, []Mutation{{Operation: Update, ChangedPaths: []string{"category"}}}, mutations)
}

func TestObservePlanIsBounded(t *testing.T) {
	w := Writes{Observe: true}
	for i := range 110 {
		w.RecordDrift("settings", string(rune('A'+i)))
	}
	plan, truncated := w.Differences()
	assert.Len(t, plan, 100)
	assert.True(t, truncated)
}
