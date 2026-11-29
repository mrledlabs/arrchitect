// Package nzbhydra2 reads and updates the NZBHydra2 admin configuration.
package nzbhydra2

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/kyleseneker/arrchitect/internal/failure"
	"github.com/kyleseneker/arrchitect/internal/httpapi"
	"github.com/kyleseneker/arrchitect/internal/secrets"
)

const (
	configPath = "/internalapi/config"
	csrfCookie = "HYDRA-XSRF-TOKEN"
	csrfHeader = "X-XSRF-TOKEN"

	// Unchanged is the placeholder the admin API uses for existing secrets.
	Unchanged = "***UNCHANGED***"
)

// Config holds a full GET snapshot. Fields outside the modeled sections stay
// opaque so that a whole-config PUT preserves them, including masked secrets.
type Config struct {
	raw       map[string]json.RawMessage
	Searching map[string]json.RawMessage
	Indexers  []map[string]json.RawMessage
}

type Client struct {
	hc *httpapi.HTTPClient
}

func NewClient(hc *httpapi.HTTPClient) *Client { return &Client{hc: hc} }

func (c *Client) BaseURL() string { return c.hc.BaseURL() }

// HTTPOptions prevents redirects to login pages or proxies from being mistaken
// for successful configuration requests.
func HTTPOptions() []httpapi.HTTPClientOption {
	return []httpapi.HTTPClientOption{httpapi.WithDisableRedirect()}
}

// BasicAuth configures the administrator credentials and redacts their encoded form.
func BasicAuth(username, password string) httpapi.HTTPClientOption {
	secrets.RememberSecret(base64.StdEncoding.EncodeToString([]byte(username + ":" + password)))
	return httpapi.WithBasicAuth(username, password)
}

// ValidBaseURL reports whether a URL can be used as an admin or indexer base URL.
func ValidBaseURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		u.User == nil && u.RawQuery == "" && !u.ForceQuery && !strings.Contains(s, "#")
}

func (c *Client) GetConfig(ctx context.Context) (*Config, error) {
	if !ValidBaseURL(c.BaseURL()) {
		return nil, failure.InvalidConfig.Errorf("NZBHydra2 admin URL must be an HTTP(S) URL without credentials, query parameters or a fragment")
	}
	raw, err := c.hc.Do(ctx, http.MethodGet, configPath, nil)
	if err != nil {
		return nil, configError(err)
	}
	var cfg Config
	if json.Unmarshal(raw, &cfg.raw) != nil ||
		json.Unmarshal(cfg.raw["searching"], &cfg.Searching) != nil || cfg.Searching == nil ||
		json.Unmarshal(cfg.raw["indexers"], &cfg.Indexers) != nil || cfg.Indexers == nil {
		return nil, invalidSnapshot()
	}
	for _, section := range []string{"main", "auth", "categoriesConfig", "downloading", "notificationConfig", "emby", "externalTools", "genericStorage"} {
		var obj map[string]json.RawMessage
		if json.Unmarshal(cfg.raw[section], &obj) != nil || obj == nil {
			return nil, invalidSnapshot()
		}
	}
	return &cfg, nil
}

func invalidSnapshot() error {
	return failure.InvalidConfig.Errorf("NZBHydra2 did not return a complete admin configuration; check the URL, version and credentials")
}

func (c *Client) SaveConfig(ctx context.Context, cfg *Config) error {
	payload := maps.Clone(cfg.raw)
	for key, value := range map[string]any{"searching": cfg.Searching, "indexers": cfg.Indexers} {
		raw, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encoding NZBHydra2 %s: %w", key, err)
		}
		payload[key] = raw
	}
	headers := make(http.Header)
	if token := c.hc.CookieValueAt(csrfCookie, configPath); token != "" {
		headers.Set(csrfHeader, token)
	}
	raw, err := c.hc.DoWithHeaders(ctx, http.MethodPut, configPath, payload, headers)
	if err != nil {
		return configError(err)
	}
	var result struct {
		OK *bool `json:"ok"`
	}
	if json.Unmarshal(raw, &result) != nil || result.OK == nil {
		return errors.New("NZBHydra2 returned an invalid config save response")
	}
	if !*result.OK {
		return failure.InvalidConfig.Errorf("NZBHydra2 rejected the configuration; check its admin UI or logs for validation errors")
	}
	return nil
}

// Config errors can echo credentials already stored in the app, which the
// operator's secret redactor does not know. Report only the HTTP status.
func configError(err error) error {
	apiErr, ok := errors.AsType[*httpapi.APIError](err)
	if !ok {
		return err
	}
	kind := failure.KindOf(err)
	switch apiErr.StatusCode {
	case http.StatusNotFound:
		kind = failure.InvalidConfig
	case http.StatusFound, http.StatusSeeOther:
		kind = failure.Unauthorized
	}
	return kind.Errorf("NZBHydra2 admin config API returned HTTP %d", apiErr.StatusCode)
}
