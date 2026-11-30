package export

import (
	"github.com/kyleseneker/arrchitect/internal/client/transmission"
	"github.com/kyleseneker/arrchitect/internal/failure"
)

func exportTransmission(r *reader) (map[string]any, error) {
	if !transmission.ValidURL(r.hc.BaseURL()) {
		return nil, failure.InvalidConfig.Errorf("Transmission needs an HTTP(S) RPC base URL without credentials, a query or a fragment")
	}
	if (r.username == "") != (r.password == "") {
		return nil, failure.InvalidConfig.Errorf("Transmission HTTP Basic authentication needs both username and password")
	}
	settings, err := transmission.NewClient(r.hc, r.username, r.password).GetSettings(r.ctx)
	if err != nil {
		return nil, err
	}
	spec := map[string]any{"settings": settings}
	if r.username != "" {
		spec["connection"] = map[string]any{
			"usernameSecretRef": r.creds.ref(r.username, "username"),
			"passwordSecretRef": r.creds.ref(r.password, "password"),
		}
	}
	return spec, nil
}
