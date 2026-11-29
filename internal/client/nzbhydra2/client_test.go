package nzbhydra2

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

const snapshot = `{"main":{"apiKey":"***UNCHANGED***"},"auth":{},"indexers":[],"searching":{"timeout":20},
"categoriesConfig":{},"downloading":{},"notificationConfig":{},"emby":{},"externalTools":{},"genericStorage":{},"future":{"largeNumber":9007199254740993}}`

func TestConfigRoundTrip(t *testing.T) {
	const base = "/hydra"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, base+configPath, r.URL.Path)
		user, pass, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, "test-admin", user)
		assert.Equal(t, "dummy-password", pass)
		switch r.Method {
		case http.MethodGet:
			http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: "abc", Path: base + "/internalapi"})
			_, _ = fmt.Fprint(w, snapshot)
		case http.MethodPut:
			assert.Equal(t, "abc", r.Header.Get(csrfHeader))
			cookie, err := r.Cookie(csrfCookie)
			if assert.NoError(t, err) {
				assert.Equal(t, "abc", cookie.Value)
			}
			var sent map[string]json.RawMessage
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
			assert.Equal(t, `{"timeout":30}`, string(sent["searching"]))
			assert.Equal(t, `{"largeNumber":9007199254740993}`, string(sent["future"]))
			assert.JSONEq(t, `{"apiKey":"***UNCHANGED***"}`, string(sent["main"]))
			_, _ = fmt.Fprint(w, `{"ok":true}`)
		default:
			assert.Fail(t, "unexpected request", r.Method)
		}
	}))
	t.Cleanup(srv.Close)
	hc, err := httpapi.NewHTTPClient(srv.URL+base, httpapi.AuthNone, append(HTTPOptions(),
		BasicAuth("test-admin", "dummy-password"), httpapi.WithTransport(srv.Client().Transport))...)
	require.NoError(t, err)
	c := NewClient(hc)
	cfg, err := c.GetConfig(t.Context())
	require.NoError(t, err)
	cfg.Searching["timeout"] = json.RawMessage(`30`)
	require.NoError(t, c.SaveConfig(t.Context(), cfg))
}

func TestConfigFailuresDoNotExposeResponseBodies(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		kind   failure.Kind
		read   bool
	}{
		{"partial snapshot", 200, `{"indexers":[],"searching":{}}`, failure.InvalidConfig, true},
		{"login page", 200, `<html>live-credential</html>`, failure.InvalidConfig, true},
		{"redirect", 302, `live-credential`, failure.Unauthorized, true},
		{"not authorized", 401, `{"message":"live-credential"}`, failure.Unauthorized, true},
		{"validation failure", 200, `{"ok":false,"errorMessages":["live-credential"]}`, failure.InvalidConfig, false},
		{"invalid save response", 200, `{"details":"live-credential"}`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !tc.read && r.Method == http.MethodGet {
					_, _ = fmt.Fprint(w, snapshot)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			t.Cleanup(srv.Close)
			hc, err := httpapi.NewHTTPClient(srv.URL, httpapi.AuthNone, append(HTTPOptions(), httpapi.WithTransport(srv.Client().Transport))...)
			require.NoError(t, err)
			c := NewClient(hc)
			cfg, err := c.GetConfig(t.Context())
			if !tc.read {
				require.NoError(t, err)
				err = c.SaveConfig(t.Context(), cfg)
			}
			require.Error(t, err)
			assert.Equal(t, tc.kind, failure.KindOf(err))
			assert.NotContains(t, err.Error(), "live-credential")
		})
	}
}
