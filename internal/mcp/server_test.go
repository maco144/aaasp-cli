package mcp

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/maco144/aaasp-cli/internal/api"
)

type apiCall struct {
	Method, URI string
	Body        map[string]any
}

// session runs Serve over a pipe, as an MCP client would over stdio, against
// an API that answers with reply and records each request.
type session struct {
	t     *testing.T
	in    *io.PipeWriter
	out   *bufio.Reader
	calls chan apiCall
	done  chan error
}

func newSession(t *testing.T, status int, reply string) *session {
	t.Helper()
	calls := make(chan apiCall, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := apiCall{Method: r.Method, URI: r.RequestURI}
		_ = json.NewDecoder(r.Body).Decode(&c.Body)
		calls <- c
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	s := &session{t: t, in: inW, out: bufio.NewReader(outR), calls: calls, done: make(chan error, 1)}
	server := NewServer(api.New(srv.URL, "k"), "test", io.Discard)
	go func() {
		err := server.Serve(inR, outW)
		outW.Close()
		s.done <- err
	}()
	t.Cleanup(func() { inW.Close() })
	return s
}

func (s *session) send(line string) {
	s.t.Helper()
	if _, err := io.WriteString(s.in, line+"\n"); err != nil {
		s.t.Fatal(err)
	}
}

// recv reads the next response line.
func (s *session) recv() map[string]any {
	s.t.Helper()
	type result struct {
		line string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		line, err := s.out.ReadString('\n')
		ch <- result{line, err}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			s.t.Fatalf("reading response: %v", r.err)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(r.line), &m); err != nil {
			s.t.Fatalf("response is not JSON: %q", r.line)
		}
		if m["jsonrpc"] != "2.0" {
			s.t.Errorf("jsonrpc = %v in %s", m["jsonrpc"], r.line)
		}
		return m
	case <-time.After(5 * time.Second):
		s.t.Fatal("no response")
		return nil
	}
}

// close ends the input and checks that Serve returns cleanly with nothing
// more written.
func (s *session) close() {
	s.t.Helper()
	s.in.Close()
	rest := make(chan []byte, 1)
	go func() { b, _ := io.ReadAll(s.out); rest <- b }()
	select {
	case b := <-rest:
		if len(b) > 0 {
			s.t.Errorf("unexpected output: %s", b)
		}
	case <-time.After(5 * time.Second):
		s.t.Fatal("Serve did not stop at the end of input")
	}
	if err := <-s.done; err != nil {
		s.t.Errorf("Serve: %v", err)
	}
}

func (s *session) call(id int, tool string, args map[string]any) map[string]any {
	s.t.Helper()
	req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": args}})
	s.send(string(req))
	resp := s.recv()
	if resp["id"] != float64(id) {
		s.t.Errorf("id = %v, want %d", resp["id"], id)
	}
	return resp
}

func toolText(t *testing.T, resp map[string]any) (string, bool) {
	t.Helper()
	res, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", resp)
	}
	content, _ := res["content"].([]any)
	if len(content) != 1 {
		t.Fatalf("content = %v", res["content"])
	}
	block, _ := content[0].(map[string]any)
	isErr, _ := res["isError"].(bool)
	return block["text"].(string), isErr
}

func errCode(t *testing.T, resp map[string]any) float64 {
	t.Helper()
	e, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatalf("want an error, got %v", resp)
	}
	return e["code"].(float64)
}

func TestServeHandshakeAndToolsList(t *testing.T) {
	s := newSession(t, 200, `{}`)
	s.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)
	init := s.recv()["result"].(map[string]any)
	if init["protocolVersion"] != "2024-11-05" || init["serverInfo"].(map[string]any)["version"] != "test" {
		t.Errorf("initialize = %v", init)
	}

	s.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	s.send(`{"jsonrpc":"2.0","id":"p","method":"ping"}`)
	if resp := s.recv(); resp["id"] != "p" { // the notification got no answer
		t.Errorf("ping answer = %v", resp)
	}

	s.send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var names []string
	for _, tool := range s.recv()["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	if got := strings.Join(names, ","); got != "dispatch_run,get_run,list_deployments,list_agents" {
		t.Errorf("tools = %s", got)
	}
	s.close()
}

func TestServeBadInput(t *testing.T) {
	s := newSession(t, 200, `{}`)

	s.send(`{not json`)
	resp := s.recv()
	if id, ok := resp["id"]; !ok || id != nil {
		t.Errorf("parse error id = %v (present %v), want null", id, ok)
	}
	if errCode(t, resp) != CodeParseError {
		t.Errorf("parse error = %v", resp)
	}

	// Valid JSON that is not a Request: invalid request, keeping a readable id.
	s.send(`{"jsonrpc":"2.0","id":2,"method":["initialize"]}`)
	if resp := s.recv(); resp["id"] != float64(2) || errCode(t, resp) != CodeInvalidRequest {
		t.Errorf("wrong-typed method = %v", resp)
	}
	s.send(`{"jsonrpc":"2.0","id":"a","params":{},"method":1}`)
	if resp := s.recv(); resp["id"] != "a" || errCode(t, resp) != CodeInvalidRequest {
		t.Errorf("wrong-typed method, string id = %v", resp)
	}
	for _, line := range []string{`{"jsonrpc":"2.0","id":{"x":1},"method":1}`, `{"method":1}`, `[1,2]`} {
		s.send(line)
		resp := s.recv()
		if id, ok := resp["id"]; !ok || id != nil || errCode(t, resp) != CodeInvalidRequest {
			t.Errorf("%s = %v, want invalid request with id null", line, resp)
		}
	}

	s.send(``) // blank lines are skipped
	s.send(`{"jsonrpc":"2.0","id":3,"method":"no/such"}`)
	if resp := s.recv(); resp["id"] != float64(3) || errCode(t, resp) != CodeMethodNotFound {
		t.Errorf("unknown method = %v", resp)
	}

	s.send(`{"jsonrpc":"2.0","method":"notifications/unknown"}`) // no answer
	s.send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"no_such_tool"}}`)
	resp = s.recv()
	if resp["id"] != float64(4) || errCode(t, resp) != CodeMethodNotFound ||
		!strings.Contains(resp["error"].(map[string]any)["message"].(string), "no_such_tool") {
		t.Errorf("unknown tool = %v", resp)
	}

	s.send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":"nope"}`)
	if resp := s.recv(); errCode(t, resp) != CodeInvalidParams {
		t.Errorf("bad params = %v", resp)
	}

	if text, isErr := toolText(t, s.call(6, "dispatch_run", map[string]any{})); !isErr || !strings.Contains(text, "goal") {
		t.Errorf("dispatch_run without goal = %q, %v", text, isErr)
	}
	if text, isErr := toolText(t, s.call(7, "get_run", map[string]any{})); !isErr || !strings.Contains(text, "run_id") {
		t.Errorf("get_run without run_id = %q, %v", text, isErr)
	}
	s.close()
	if len(s.calls) != 0 {
		t.Errorf("bad input reached the API: %d calls", len(s.calls))
	}
}

func TestServeToolRequests(t *testing.T) {
	cases := []struct {
		tool string
		args map[string]any
		want apiCall
	}{
		{"dispatch_run", map[string]any{"goal": "fix it"}, apiCall{"POST", "/v1/dispatch", map[string]any{"goal": "fix it"}}},
		{"dispatch_run", map[string]any{"goal": "fix it", "skill_hint": "triage"},
			apiCall{"POST", "/v1/dispatch", map[string]any{"goal": "fix it", "skill_hint": "triage"}}},
		{"get_run", map[string]any{"run_id": "run-1"}, apiCall{"GET", "/v1/runs/run-1", nil}},
		{"list_deployments", nil, apiCall{"GET", "/v1/deployments", nil}},
		{"list_agents", nil, apiCall{"GET", "/v1/agents", nil}},
	}
	for _, c := range cases {
		t.Run(c.tool, func(t *testing.T) {
			reply := `{"id":"run-1"}`
			if c.tool == "list_agents" {
				reply = `[{"id":"agent-1"}]`
			}
			s := newSession(t, 200, reply)
			text, isErr := toolText(t, s.call(1, c.tool, c.args))
			if isErr {
				t.Errorf("tool error: %s", text)
			}
			var got apiCall
			select {
			case got = <-s.calls:
			case <-time.After(5 * time.Second):
				t.Fatal("the tool sent no API request")
			}
			if got.Method != c.want.Method || got.URI != c.want.URI {
				t.Errorf("sent %s %s, want %s %s", got.Method, got.URI, c.want.Method, c.want.URI)
			}
			if !reflect.DeepEqual(got.Body, c.want.Body) {
				t.Errorf("body %v, want %v", got.Body, c.want.Body)
			}
			s.close()
		})
	}
}

func TestServeToolAPIErrorIsAToolResult(t *testing.T) {
	s := newSession(t, 502, "upstream unavailable")
	text, isErr := toolText(t, s.call(1, "list_deployments", nil))
	if !isErr || !strings.Contains(text, "502") || !strings.Contains(text, "upstream unavailable") {
		t.Errorf("got %q, isError %v", text, isErr)
	}
	s.close()
}

func TestInitializeProtocolVersion(t *testing.T) {
	latest := SupportedVersions[0]
	for _, tc := range []struct{ params, want string }{
		{`{"protocolVersion":"2024-11-05"}`, "2024-11-05"},
		{`{"protocolVersion":"2025-06-18"}`, "2025-06-18"},
		{`{"protocolVersion":"2025-03-26"}`, latest}, // needs batches, not supported
		{`{"protocolVersion":"2099-01-01"}`, latest},
		{`{"protocolVersion":7}`, latest},
		{`{}`, latest},
		{`null`, latest},
	} {
		s := newSession(t, 200, `{}`)
		s.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":` + tc.params + `}`)
		if got := s.recv()["result"].(map[string]any)["protocolVersion"]; got != tc.want {
			t.Errorf("params %s: protocolVersion = %v, want %s", tc.params, got, tc.want)
		}
		s.close()
	}
	s := newSession(t, 200, `{}`)
	s.send(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	if got := s.recv()["result"].(map[string]any)["protocolVersion"]; got != latest {
		t.Errorf("no params: protocolVersion = %v, want %s", got, latest)
	}
	s.close()
}
