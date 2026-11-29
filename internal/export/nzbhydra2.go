package export

import (
	"encoding/json"

	hydraclient "github.com/kyleseneker/arrchitect/internal/client/nzbhydra2"
)

func exportNZBHydra2(r *reader) (map[string]any, error) {
	cfg, err := hydraclient.NewClient(r.hc).GetConfig(r.ctx)
	if err != nil {
		return nil, err
	}
	spec := map[string]any{}
	if r.username != "" {
		spec["connection"] = map[string]any{"basicAuth": map[string]any{
			"usernameSecretRef": r.creds.ref(r.username, "username"),
			"passwordSecretRef": r.creds.ref(r.password, "password"),
		}}
	}
	searching := hydraFields(cfg.Searching, "timeout", "maxAge", "ignorePassworded")
	if len(searching) > 0 {
		spec["searching"] = searching
	}
	var indexers []map[string]any
	for _, row := range cfg.Indexers {
		item := hydraFields(row, "name", "host", "searchModuleType", "apiPath", "state", "score")
		host, _ := item["host"].(string)
		name, _ := item["name"].(string)
		if name == "" || !hydraclient.ValidBaseURL(host) ||
			(item["searchModuleType"] != "NEWZNAB" && item["searchModuleType"] != "TORZNAB") {
			r.warn("skipped an NZBHydra2 indexer without a supported module or host")
			continue
		}
		if item["state"] != "ENABLED" && item["state"] != "DISABLED_USER" {
			delete(item, "state")
		}
		var key string
		if json.Unmarshal(row["apiKey"], &key) == nil && key != "" {
			if key == hydraclient.Unchanged {
				key = ""
			}
			item["apiKeySecretRef"] = r.creds.ref(key, "indexer", name, "api-key")
		}
		indexers = append(indexers, item)
	}
	if len(indexers) > 0 {
		spec["indexers"] = indexers
	}
	return spec, nil
}

func hydraFields(from map[string]json.RawMessage, keys ...string) map[string]any {
	out := make(map[string]any, len(keys))
	for _, key := range keys {
		var val any
		if json.Unmarshal(from[key], &val) == nil && val != nil && val != "" {
			out[key] = val
		}
	}
	return out
}
