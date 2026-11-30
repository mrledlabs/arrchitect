package transmission

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kyleseneker/arrchitect/internal/failure"
	"github.com/kyleseneker/arrchitect/internal/httpapi"
)

func TestSessionRPC(t *testing.T) {
	for _, tc := range []struct{ version, get, set, params, key, ratio, getReply, setReply string }{
		{"", "session-get", "session-set", "arguments", "speed-limit-up", "seedRatioLimit", `{"result":"success","arguments":{"speed-limit-up":12,"seedRatioLimit":2}}`, `{"result":"success"}`},
		{"6.0.1", "session_get", "session_set", "params", "speed_limit_up", "seed_ratio_limit", `{"jsonrpc":"2.0","id":1,"result":{"speed_limit_up":12,"seed_ratio_limit":2}}`, `{"jsonrpc":"2.0","id":1,"result":{}}`},
	} {
		t.Run(tc.get, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/transmission/rpc", r.URL.Path)
				name, pass, _ := r.BasicAuth()
				assert.Equal(t, "operator", name)
				assert.Equal(t, "test-password", pass)
				if r.Header.Get(sessionHeader) == "" {
					w.Header().Set(sessionHeader, "fake-session")
					if tc.version != "" {
						w.Header().Set("X-Transmission-Rpc-Version", tc.version)
					}
					w.WriteHeader(http.StatusConflict)
					return
				}
				assert.Equal(t, "fake-session", r.Header.Get(sessionHeader))
				var body map[string]any
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				if tc.version != "" {
					assert.Equal(t, "2.0", body["jsonrpc"])
				}
				switch body["method"] {
				case tc.get:
					_, _ = fmt.Fprint(w, tc.getReply)
				case tc.set:
					assert.Equal(t, map[string]any{tc.key: float64(0), tc.ratio: 1.25}, body[tc.params])
					_, _ = fmt.Fprint(w, tc.setReply)
				default:
					assert.Fail(t, "unexpected RPC method")
				}
			}))
			t.Cleanup(srv.Close)
			hc, err := httpapi.NewHTTPClient(srv.URL+"/transmission", httpapi.AuthNone, append(HTTPOptions(), httpapi.WithTransport(srv.Client().Transport))...)
			require.NoError(t, err)
			c := NewClient(hc, "operator", "test-password")
			settings, err := c.GetSettings(t.Context())
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"speedLimitUp": float64(12), "seedRatioLimit": float64(2)}, settings)
			require.NoError(t, c.SetSettings(t.Context(), map[string]any{"speedLimitUp": 0, "seedRatioLimit": 1.25}))
		})
	}
}

func TestSessionRPCDoesNotReportServerErrorBodies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, `{"message":"credential-from-server"}`)
	}))
	t.Cleanup(srv.Close)
	hc, err := httpapi.NewHTTPClient(srv.URL, httpapi.AuthNone, httpapi.WithTransport(srv.Client().Transport))
	require.NoError(t, err)
	_, err = NewClient(hc, "", "").GetSettings(t.Context())
	require.Error(t, err)
	assert.Equal(t, failure.Unauthorized, failure.KindOf(err))
	assert.NotContains(t, err.Error(), "credential-from-server")
}
