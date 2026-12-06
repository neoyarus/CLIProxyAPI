package executor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executionregistry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

type terminalCodexHomeDispatcher struct {
	auth  cliproxyauth.Auth
	calls atomic.Int32
}

func (*terminalCodexHomeDispatcher) HeartbeatOK() bool { return true }
func (d *terminalCodexHomeDispatcher) RPopAuth(context.Context, string, string, http.Header, int) ([]byte, error) {
	d.calls.Add(1)
	return json.Marshal(d.auth)
}
func (*terminalCodexHomeDispatcher) AbortAmbiguousDispatch() {}

func TestHomeCodexTerminalStreamFailureUsesFreshDispatchOnNextRequest(t *testing.T) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var connections atomic.Int32
	allowTerminal := make(chan struct{})
	releaseTerminal := sync.OnceFunc(func() { close(allowTerminal) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, errUpgrade := upgrader.Upgrade(w, r, nil)
		if errUpgrade != nil {
			t.Errorf("upgrade websocket: %v", errUpgrade)
			return
		}
		defer func() { _ = conn.Close() }()
		if _, _, errRead := conn.ReadMessage(); errRead != nil {
			return
		}
		if connections.Add(1) == 1 {
			_ = conn.WriteJSON(map[string]any{"type": "response.created", "response": map[string]any{"id": "response-1"}})
			// Exercise a terminal failure after the first response reaches the caller.
			<-allowTerminal
			_ = conn.WriteJSON(map[string]any{"type": "error", "status": http.StatusBadGateway, "error": map[string]any{"message": "terminal failure"}})
		} else {
			_ = conn.WriteJSON(map[string]any{"type": "response.completed", "response": map[string]any{"id": "response-2", "output": []any{}}})
		}
		for {
			if _, _, errRead := conn.ReadMessage(); errRead != nil {
				return
			}
		}
	}))
	defer server.Close()
	defer releaseTerminal()

	dispatcher := &terminalCodexHomeDispatcher{auth: cliproxyauth.Auth{
		ID:       "home-codex",
		Provider: "codex",
		Status:   cliproxyauth.StatusActive,
		Attributes: map[string]string{
			"api_key":  "test-key",
			"base_url": server.URL,
		},
	}}
	manager := cliproxyauth.NewManager(nil, nil, nil)
	manager.SetConfig(&config.Config{Home: config.HomeConfig{Enabled: true}})
	manager.PublishHomeDispatch(dispatcher, executionregistry.New(), 1)
	manager.RegisterExecutor(NewCodexWebsocketsExecutor(&config.Config{}))
	defer manager.CloseExecutionSession("terminal-home-session")

	testCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx := cliproxyexecutor.WithDownstreamWebsocket(testCtx)
	opts := cliproxyexecutor.Options{
		Stream:         true,
		SourceFormat:   sdktranslator.FormatOpenAIResponse,
		ResponseFormat: sdktranslator.FormatOpenAIResponse,
		Metadata: map[string]any{
			cliproxyexecutor.ExecutionSessionMetadataKey: "terminal-home-session",
		},
	}
	request := cliproxyexecutor.Request{Model: "gpt-5-codex", Payload: []byte(`{"model":"gpt-5-codex","input":[]}`)}

	first, errFirst := manager.ExecuteStream(ctx, []string{"codex"}, request, opts)
	if errFirst != nil {
		t.Fatalf("first ExecuteStream() error = %v", errFirst)
	}
	if chunk, ok := <-first.Chunks; !ok || chunk.Err != nil || len(chunk.Payload) == 0 {
		t.Fatalf("first chunk = %+v, open = %t, want the initial response event", chunk, ok)
	}
	releaseTerminal()
	var terminalErr error
	for chunk := range first.Chunks {
		if chunk.Err != nil {
			terminalErr = chunk.Err
		}
	}
	if terminalErr == nil || !strings.Contains(terminalErr.Error(), "terminal failure") {
		t.Fatalf("first stream error = %v, want the upstream terminal failure", terminalErr)
	}

	second, errSecond := manager.ExecuteStream(ctx, []string{"codex"}, request, opts)
	if errSecond != nil {
		t.Fatalf("second ExecuteStream() error = %v", errSecond)
	}
	var receivedResponse bool
	for chunk := range second.Chunks {
		if chunk.Err != nil {
			t.Fatalf("second stream error = %v", chunk.Err)
		}
		receivedResponse = receivedResponse || len(chunk.Payload) > 0
	}
	if !receivedResponse {
		t.Fatal("second stream did not deliver a response")
	}
	if got := dispatcher.calls.Load(); got != 2 {
		t.Fatalf("Home RPOP calls = %d, want 2 after terminal failure", got)
	}
	if got := connections.Load(); got != 2 {
		t.Fatalf("websocket connections = %d, want 2", got)
	}
}
