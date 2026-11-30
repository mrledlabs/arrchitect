package downloads

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/kyleseneker/arrchitect/api/downloads/v1alpha1"
	"github.com/kyleseneker/arrchitect/internal/engine"
	"github.com/kyleseneker/arrchitect/internal/testnet"
)

func TestTransmissionOnlyWritesDeclaredDrift(t *testing.T) {
	var writes atomic.Int32
	srv := testnet.Serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method    string         `json:"method"`
			Arguments map[string]any `json:"arguments"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		switch req.Method {
		case "session-get":
			if writes.Load() != 0 {
				_, _ = fmt.Fprint(w, `{"result":"success","arguments":{"speed-limit-up":0,"download-queue-enabled":false,"speed-limit-down":32}}`)
			} else {
				_, _ = fmt.Fprint(w, `{"result":"success","arguments":{"speed-limit-up":100,"download-queue-enabled":false,"speed-limit-down":32}}`)
			}
		case "session-set":
			writes.Add(1)
			assert.Equal(t, map[string]any{"speed-limit-up": float64(0)}, req.Arguments)
			_, _ = fmt.Fprint(w, `{"result":"success"}`)
		default:
			assert.Fail(t, "unexpected RPC method")
		}
	}))
	r := &TransmissionReconciler{}
	obj := &api.Transmission{Spec: api.TransmissionSpec{
		Connection: api.TransmissionConnection{URL: srv.URL + "/transmission"},
		Settings:   &api.TransmissionSettings{SpeedLimitUp: new(int32(0)), DownloadQueueEnabled: new(false)},
	}}
	run := func(observe bool) *engine.Pass {
		t.Helper()
		conn, err := r.connect(t.Context(), obj)
		require.NoError(t, err)
		pass := engine.NewPass("transmission", t.Name(), engine.SyncPolicy{Observe: observe}, nil)
		require.Empty(t, syncTransmission(t.Context(), conn, obj, pass))
		return pass
	}
	plan, _ := run(true).Differences()
	require.Len(t, plan, 1)
	assert.Equal(t, "speedLimitUp", plan[0].Path)
	assert.Equal(t, "100", plan[0].Current)
	assert.Equal(t, "0", plan[0].Desired)
	assert.Zero(t, writes.Load())
	run(false)
	run(false)
	assert.Equal(t, int32(1), writes.Load())
}
