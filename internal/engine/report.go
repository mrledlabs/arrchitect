package engine

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	common "github.com/kyleseneker/arrchitect/api/common/v1alpha1"
	"github.com/kyleseneker/arrchitect/internal/jsondiff"
	"github.com/kyleseneker/arrchitect/internal/secrets"
)

const (
	Create         = "create"
	Update         = "update"
	Delete         = "delete"
	maxDifferences = 100
)

// Change describes one application mutation. Only the reporting layer decides
// which fields and values are safe to expose.
type Change struct {
	Kind, Name string
	Operation  string
	fields     []fieldChange
}

type fieldChange struct {
	path             string
	current, desired any
	sensitive        bool
}

// Describe compares the actual write payload with the state that it replaces.
// includeMasked reports a known or necessary masked-credential write.
func Describe(kind, name, operation string, current, next map[string]any, includeMasked bool) Change {
	change := Change{Kind: kind, Name: name, Operation: operation}
	collectFields(&change, current, next, includeMasked)
	return change
}

func collectFields(change *Change, current, next map[string]any, includeMasked bool) {
	keys := make(map[string]struct{}, len(current)+len(next))
	for k := range current {
		keys[k] = struct{}{}
	}
	for k := range next {
		keys[k] = struct{}{}
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if len(change.fields) > maxDifferences {
			return
		}
		old, before := current[k]
		want, after := next[k]
		if k == "fields" {
			collectFields(change, providerFields(old), providerFields(want), includeMasked)
			continue
		}
		masked := secrets.IsMasked(old)
		if before == after && jsondiff.Equal(old, want) || masked && !includeMasked {
			continue
		}
		if masked || credentialFields[k] {
			field := fieldChange{sensitive: true}
			if credentialFields[k] {
				field.path = k
			}
			change.fields = append(change.fields, field)
			continue
		}
		if !publicFields[k] {
			change.fields = append(change.fields, fieldChange{sensitive: true})
			continue
		}
		field := fieldChange{path: k, current: old, desired: want}
		if !publicScalar(k, old) || !publicScalar(k, want) {
			field.current, field.desired, field.sensitive = nil, nil, true
		}
		change.fields = append(change.fields, field)
	}
}

func providerFields(v any) map[string]any {
	entries, _ := v.([]any)
	if entries == nil {
		return nil
	}
	out := make(map[string]any, len(entries))
	for _, entry := range entries {
		m, _ := entry.(map[string]any)
		if name, ok := m["name"].(string); ok && name != "fields" {
			out[name] = m["value"]
		}
	}
	return out
}

var publicFields = map[string]bool{
	"category": true, "tvCategory": true, "movieCategory": true, "musicCategory": true, "bookCategory": true,
	"enable": true, "enabled": true, "priority": true, "port": true, "useSsl": true, "timeout": true,
	"maxAge": true, "ignorePassworded": true, "score": true,
	"speedLimitDown": true, "speedLimitDownEnabled": true, "speedLimitUp": true, "speedLimitUpEnabled": true,
	"downloadQueueEnabled": true, "downloadQueueSize": true, "seedQueueEnabled": true, "seedQueueSize": true,
	"seedRatioLimit": true, "seedRatioLimited": true, "startAddedTorrents": true, "incompleteDirEnabled": true,
}

var credentialFields = map[string]bool{
	"password": true, "username": true, "apiKey": true, "token": true, "secret": true,
}

var categoryValue = regexp.MustCompile(`^[a-zA-Z0-9 _.-]{1,64}$`)

func publicScalar(path string, v any) bool {
	switch value := v.(type) {
	case nil, bool, float64, int, int32, int64:
		return true
	case string:
		category := strings.HasSuffix(strings.ToLower(path), "category")
		return category && categoryValue.MatchString(value) && secrets.Redact(value) == value && !secrets.IsMasked(value)
	default:
		return false
	}
}

func reportScalar(v any) string {
	if v == nil {
		return ""
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

func (c Change) operation() string {
	if c.Operation == "" {
		return Update
	}
	return c.Operation
}

func (w *Writes) plan(c Change) {
	base := common.Difference{Section: summaryName(c.Kind), Item: summaryName(c.Name), Operation: c.operation()}
	if len(c.fields) == 0 {
		w.addDifference(base)
	}
	for _, f := range c.fields {
		d := base
		d.Path = f.path
		if f.sensitive {
			d.Sensitive = new(true)
		} else {
			d.Current, d.Desired = reportScalar(f.current), reportScalar(f.desired)
		}
		w.addDifference(d)
	}
}

func summaryName(s string) string {
	runes := []rune(secrets.Redact(s))
	return string(runes[:min(120, len(runes))])
}

func (w *Writes) addDifference(d common.Difference) {
	if slices.ContainsFunc(w.differences, func(existing common.Difference) bool {
		return existing.Section == d.Section && existing.Item == d.Item && existing.Operation == d.Operation &&
			existing.Path == d.Path && existing.Current == d.Current && existing.Desired == d.Desired &&
			(existing.Sensitive != nil) == (d.Sensitive != nil)
	}) {
		return
	}
	if len(w.differences) == maxDifferences {
		w.truncated = true
		return
	}
	w.differences = append(w.differences, d)
}

// Differences returns a bounded, redacted observe plan.
func (w *Writes) Differences() ([]common.Difference, bool) {
	return slices.Clone(w.differences), w.truncated
}

// Mutation is safe to send to operational logs or Events. Paths are from a
// static allowlist and are omitted for potentially sensitive changes.
type Mutation struct {
	Operation    string
	ChangedPaths []string
}

func (c Change) mutation() Mutation {
	m := Mutation{Operation: c.operation()}
	for _, f := range c.fields {
		if !f.sensitive && f.path != "" && !slices.Contains(m.ChangedPaths, f.path) {
			m.ChangedPaths = append(m.ChangedPaths, f.path)
		}
	}
	return m
}
