// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package mcp

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHTTPHandler_SessionlessClient simulates a client of the new sessionless
// MCP protocol (>= 2026-07-28): requests carry protocolVersion in _meta and
// no Mcp-Session-Id header is ever sent or returned.
func TestHTTPHandler_SessionlessClient(t *testing.T) {
	s := NewServer(NewClientForHandler(mockAPI()), "test", logr.Discard())
	h := s.HTTPHandler()
	srv := httptest.NewServer(h)
	defer srv.Close()

	post := func(body string) *http.Response {
		req, err := http.NewRequestWithContext(context.Background(), "POST", srv.URL+"/mcp", bytes.NewBufferString(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}

	// Sessionless tools/call: protocol version declared per-request in _meta (SEP-2575).
	resp := post(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{
		"name":"list_domains","arguments":{},
		"_meta":{"io.modelcontextprotocol/protocolVersion":{"protocolVersion":"2026-07-28"}}}}`)
	assert.Equal(t, http.StatusOK, resp.StatusCode, "sessionless request should be accepted")
	assert.Empty(t, resp.Header.Get("Mcp-Session-Id"), "sessionless server must not return a session ID")
	assert.Contains(t, "application/json, text/event-stream", resp.Header.Get("Content-Type"))

	// A legacy initialize must not return a session ID either: GetSessionID is
	// suppressed so every request is served by an ephemeral session.
	resp = post(`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{
		"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	assert.Equal(t, http.StatusOK, resp.StatusCode, "legacy initialize should be accepted")
	assert.Empty(t, resp.Header.Get("Mcp-Session-Id"), "no session ID must be returned")
}
