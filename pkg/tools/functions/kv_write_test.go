// Copyright IBM Corp. 2025, 2026
// SPDX-License-Identifier: BUSL-1.1

package functions

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type kvWriteTestSession struct{}

func (kvWriteTestSession) Initialize()                                         {}
func (kvWriteTestSession) Initialized() bool                                   { return true }
func (kvWriteTestSession) NotificationChannel() chan<- mcp.JSONRPCNotification { return nil }

// Empty session ID: a fresh client is built per request from CONSUL_HTTP_ADDR.
func (kvWriteTestSession) SessionID() string { return "" }

type recordedRequest struct {
	method, path, rawPath string
	query                 map[string]string
	body, token           string
}

func newKVWriteTestServer(t *testing.T, status int, respBody string) (*recordedRequest, context.Context) {
	t.Helper()
	rec := &recordedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		rec.method, rec.path, rec.rawPath = r.Method, r.URL.Path, r.URL.EscapedPath()
		rec.body, rec.token = string(b), r.Header.Get("X-Consul-Token")
		rec.query = map[string]string{}
		for k := range r.URL.Query() {
			rec.query[k] = r.URL.Query().Get(k)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, respBody)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("CONSUL_HTTP_ADDR", srv.URL)
	t.Setenv("CONSUL_HTTP_TOKEN", "write-token")
	t.Setenv("CONSUL_ENTERPRISE", "false")

	ctx := server.NewMCPServer("test", "0").WithContext(context.Background(), kvWriteTestSession{})
	return rec, ctx
}

func callTool(t *testing.T, tool server.ServerTool, ctx context.Context, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = tool.Tool.Name
	req.Params.Arguments = args
	res, err := tool.Handler(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, res)
	return res
}

func resultText(res *mcp.CallToolResult) string {
	if len(res.Content) == 0 {
		return ""
	}
	if tc, ok := res.Content[0].(mcp.TextContent); ok {
		return tc.Text
	}
	return ""
}

func TestKVWriteToolDefinitions(t *testing.T) {
	put := PutKVTool(log.New())
	assert.Equal(t, "kv_put", put.Tool.Name)
	require.NotNil(t, put.Tool.Annotations.ReadOnlyHint)
	assert.False(t, *put.Tool.Annotations.ReadOnlyHint)
	assert.True(t, *put.Tool.Annotations.DestructiveHint)

	del := DeleteKVTool(log.New())
	assert.Equal(t, "kv_delete", del.Tool.Name)
	assert.False(t, *del.Tool.Annotations.ReadOnlyHint)
	assert.True(t, *del.Tool.Annotations.DestructiveHint)
}

func TestPutKVHandler(t *testing.T) {
	t.Run("sends raw value with PUT", func(t *testing.T) {
		rec, ctx := newKVWriteTestServer(t, http.StatusOK, "true\n")
		res := callTool(t, PutKVTool(log.New()), ctx, map[string]any{
			"key": "config/app/db host", "value": `{"a": 1}`, "cas": "0", "flags": "42", "dc": "dc2",
		})
		assert.False(t, res.IsError, resultText(res))
		assert.Equal(t, "true", resultText(res))
		assert.Equal(t, http.MethodPut, rec.method)
		assert.Equal(t, "/v1/kv/config/app/db host", rec.path)
		assert.Equal(t, `{"a": 1}`, rec.body, "value must be sent as-is, not JSON-encoded")
		assert.Equal(t, "write-token", rec.token)
		assert.Equal(t, map[string]string{"cas": "0", "flags": "42", "dc": "dc2"}, rec.query)
	})

	t.Run("escapes characters that would alter the URL", func(t *testing.T) {
		rec, ctx := newKVWriteTestServer(t, http.StatusOK, "true")
		callTool(t, PutKVTool(log.New()), ctx, map[string]any{"key": "a/b?recurse=true#x", "value": "v"})
		assert.Equal(t, "/v1/kv/a/b%3Frecurse=true%23x", rec.rawPath)
		assert.Empty(t, rec.query)
	})

	t.Run("reports consul errors with status", func(t *testing.T) {
		_, ctx := newKVWriteTestServer(t, http.StatusForbidden, "Permission denied")
		res := callTool(t, PutKVTool(log.New()), ctx, map[string]any{"key": "k", "value": "v"})
		assert.True(t, res.IsError)
		assert.Contains(t, resultText(res), "403")
		assert.Contains(t, resultText(res), "Permission denied")
	})

	t.Run("rejects empty key", func(t *testing.T) {
		rec, ctx := newKVWriteTestServer(t, http.StatusOK, "true")
		res := callTool(t, PutKVTool(log.New()), ctx, map[string]any{"key": " / ", "value": "v"})
		assert.True(t, res.IsError)
		assert.Empty(t, rec.method, "no request must be sent")
	})
}

func TestDeleteKVHandler(t *testing.T) {
	t.Run("deletes a single key", func(t *testing.T) {
		rec, ctx := newKVWriteTestServer(t, http.StatusOK, "true")
		res := callTool(t, DeleteKVTool(log.New()), ctx, map[string]any{"key": "config/app/x", "cas": "17"})
		assert.False(t, res.IsError, resultText(res))
		assert.Equal(t, http.MethodDelete, rec.method)
		assert.Equal(t, "/v1/kv/config/app/x", rec.path)
		assert.Equal(t, map[string]string{"cas": "17"}, rec.query)
	})

	t.Run("deletes a prefix with recurse", func(t *testing.T) {
		rec, ctx := newKVWriteTestServer(t, http.StatusOK, "true")
		res := callTool(t, DeleteKVTool(log.New()), ctx, map[string]any{"key": "config/app/", "recurse": "true"})
		assert.False(t, res.IsError, resultText(res))
		assert.Equal(t, map[string]string{"recurse": "true"}, rec.query)
	})

	t.Run("refuses empty key so the whole store cannot be wiped", func(t *testing.T) {
		rec, ctx := newKVWriteTestServer(t, http.StatusOK, "true")
		for _, key := range []string{"", "/", "  "} {
			res := callTool(t, DeleteKVTool(log.New()), ctx, map[string]any{"key": key, "recurse": "true"})
			assert.True(t, res.IsError, "key %q", key)
		}
		assert.Empty(t, rec.method, "no request must be sent")
	})

	t.Run("refuses cas with recurse", func(t *testing.T) {
		rec, ctx := newKVWriteTestServer(t, http.StatusOK, "true")
		res := callTool(t, DeleteKVTool(log.New()), ctx, map[string]any{"key": "a", "recurse": "true", "cas": "1"})
		assert.True(t, res.IsError)
		assert.Empty(t, rec.method)
	})
}
