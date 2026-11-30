// Package transmission uses the Transmission session RPC API.
package transmission

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/kyleseneker/arrchitect/internal/failure"
	"github.com/kyleseneker/arrchitect/internal/httpapi"
	"github.com/kyleseneker/arrchitect/internal/secrets"
)

const sessionHeader = "X-Transmission-Session-Id"

type Client struct {
	hc            *httpapi.HTTPClient
	auth, session string
	modern        bool
}

func HTTPOptions() []httpapi.HTTPClientOption {
	return []httpapi.HTTPClientOption{httpapi.WithDisableRedirect()}
}

// ValidURL accepts a base URL without embedded credentials, a query or a fragment.
func ValidURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil &&
		u.RawQuery == "" && !u.ForceQuery && !strings.Contains(s, "#")
}

func NewClient(hc *httpapi.HTTPClient, user, password string) *Client {
	c := &Client{hc: hc}
	if user != "" {
		encoded := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
		secrets.RememberSecret(encoded)
		c.auth = "Basic " + encoded
	}
	return c
}

func (c *Client) BaseURL() string { return c.hc.BaseURL() }

// keys maps manifest fields to modern RPC names. Legacy RPC uses hyphens
// except for the inconsistent seedRatio fields.
var keys = map[string]string{
	"downloadDir": "download_dir", "incompleteDir": "incomplete_dir", "incompleteDirEnabled": "incomplete_dir_enabled",
	"speedLimitDown": "speed_limit_down", "speedLimitDownEnabled": "speed_limit_down_enabled",
	"speedLimitUp": "speed_limit_up", "speedLimitUpEnabled": "speed_limit_up_enabled",
	"downloadQueueSize": "download_queue_size", "downloadQueueEnabled": "download_queue_enabled",
	"seedQueueSize": "seed_queue_size", "seedQueueEnabled": "seed_queue_enabled",
	"seedRatioLimit": "seed_ratio_limit", "seedRatioLimited": "seed_ratio_limited", "startAddedTorrents": "start_added_torrents",
}

func wireName(field string, modern bool) string {
	if modern {
		return keys[field]
	}
	if strings.HasPrefix(field, "seedRatio") {
		return field
	}
	return strings.ReplaceAll(keys[field], "_", "-")
}

func (c *Client) GetSettings(ctx context.Context) (map[string]any, error) {
	result, err := c.call(ctx, "get", nil)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(keys))
	for field := range keys {
		if value, ok := result[wireName(field, c.modern)]; ok {
			out[field] = value
		}
	}
	if len(out) == 0 {
		return nil, failure.InvalidConfig.Errorf("Transmission returned no recognizable session settings")
	}
	return out, nil
}

func (c *Client) SetSettings(ctx context.Context, settings map[string]any) error {
	_, err := c.call(ctx, "set", settings)
	return err
}

func (c *Client) call(ctx context.Context, verb string, settings map[string]any) (map[string]any, error) {
	for attempt := range 2 {
		args := make(map[string]any, len(settings))
		for field, value := range settings {
			if keys[field] == "" {
				return nil, failure.InvalidConfig.Errorf("Transmission cannot configure an unknown session field")
			}
			args[wireName(field, c.modern)] = value
		}
		body := map[string]any{"method": "session-" + verb}
		if c.modern {
			body = map[string]any{"jsonrpc": "2.0", "id": 1, "method": "session_" + verb}
		}
		if len(args) > 0 {
			if c.modern {
				body["params"] = args
			} else {
				body["arguments"] = args
			}
		}
		payload, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		headers := make(http.Header)
		if c.auth != "" {
			headers.Set("Authorization", c.auth)
		}
		if c.session != "" {
			headers.Set(sessionHeader, c.session)
		}
		raw, err := c.hc.DoRawWithHeaders(ctx, http.MethodPost, "/rpc", bytes.NewReader(payload), "application/json", headers)
		if err == nil {
			return rpcResult(raw, c.modern)
		}
		api, ok := errors.AsType[*httpapi.APIError](err)
		if !ok {
			return nil, err
		}
		session := api.Header.Get(sessionHeader)
		if attempt == 0 && api.StatusCode == http.StatusConflict && session != "" {
			c.session = session
			if api.Header.Get("X-Transmission-Rpc-Version") != "" {
				c.modern = true
			}
			continue
		}
		kind := failure.KindOf(err)
		if api.StatusCode == http.StatusNotFound || api.StatusCode == http.StatusMisdirectedRequest {
			kind = failure.InvalidConfig
		}
		return nil, kind.Errorf("Transmission RPC returned HTTP %d", api.StatusCode)
	}
	return nil, failure.InvalidConfig.Errorf("Transmission session ID negotiation failed")
}

func rpcResult(raw []byte, modern bool) (map[string]any, error) {
	var response struct {
		JSONRPC   string          `json:"jsonrpc"`
		ID        int             `json:"id"`
		Error     json.RawMessage `json:"error"`
		Result    json.RawMessage `json:"result"`
		Arguments map[string]any  `json:"arguments"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return nil, failure.InvalidConfig.Errorf("Transmission did not return an RPC response")
	}
	if modern {
		var value map[string]any
		if response.JSONRPC == "2.0" && response.ID == 1 && len(response.Error) == 0 && json.Unmarshal(response.Result, &value) == nil && value != nil {
			return value, nil
		}
	} else if string(response.Result) == `"success"` {
		return maps.Clone(response.Arguments), nil
	}
	return nil, failure.InvalidConfig.Errorf("Transmission rejected the session RPC request")
}
