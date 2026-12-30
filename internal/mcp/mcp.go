package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/33313/campfire/internal/core"
)

const (
	protocolVersion = "2025-06-18"
	endpoint        = "POST /mcp"
	maxRequest      = 1 << 20
)

type Server struct {
	svc     *core.Service
	version string
	tools   map[string]tool
}

func New(svc *core.Service, version string) *Server {
	s := &Server{svc: svc, version: version, tools: map[string]tool{}}
	for _, t := range s.toolset() {
		s.tools[t.Name] = t
	}
	return s
}

type tool struct {
	Name        string
	Operation   string
	Description string
	Schema      map[string]any
	Call        func(ctx context.Context, a core.Actor, args json.RawMessage) (any, error)
}

func (s *Server) Operations() []string {
	out := make([]string, 0, len(s.tools))
	for _, t := range s.tools {
		out = append(out, t.Operation)
	}
	sort.Strings(out)
	return out
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "the agent interface is request and response only", http.StatusMethodNotAllowed)
		return
	}

	var a core.Actor
	defer core.ReportPanic(r.Context(), endpoint, &a)
	a, err := s.actor(r)
	if err != nil || a.UserID == 0 {
		message := "an agent token is required"
		if err != nil {
			message = core.Report(r.Context(), endpoint, a, err).Message
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="campfire"`)
		http.Error(w, message, http.StatusUnauthorized)
		return
	}

	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequest)).Decode(&req); err != nil {
		message := "the body is not valid JSON-RPC"
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			message = core.TooLarge(big.Limit).Message
		}
		writeRPC(w, response{JSONRPC: "2.0", Error: &rpcError{codeParse, message}})
		return
	}
	if req.JSONRPC != "2.0" {
		writeRPC(w, response{JSONRPC: "2.0", ID: req.ID,
			Error: &rpcError{codeInvalidRequest, "jsonrpc must be \"2.0\""}})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	result, rpcErr := s.dispatch(r.Context(), a, req)
	writeRPC(w, response{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rpcErr})
}

func (s *Server) actor(r *http.Request) (core.Actor, error) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return core.Actor{}, nil
	}
	return s.svc.ResolveAgentToken(r.Context(), strings.TrimSpace(header[len("Bearer "):]))
}

func (s *Server) dispatch(ctx context.Context, a core.Actor, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "campfire", "version": s.version},
			"instructions": "Campfire is a kanban work tracker. You act as " + a.Username +
				" with exactly that user's permissions. Items are tickets and buckets in one " +
				"namespace: SOL-42 may be either. Any item may move to any work state at any " +
				"time; rejecting one needs a reason. To find what changed, call get_log for a team " +
				"or an item with after set to the highest seq you have seen.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.list()}, nil
	case "tools/call":
		return s.callTool(ctx, a, req.Params)
	}
	return nil, &rpcError{codeMethodNotFound, "no such method: " + req.Method}
}

func (s *Server) list() []map[string]any {
	names := make([]string, 0, len(s.tools))
	for name := range s.tools {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]map[string]any, 0, len(names))
	for _, name := range names {
		t := s.tools[name]
		out = append(out, map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"inputSchema": t.Schema,
			"annotations": toolHints[name],
		})
	}
	return out
}

func (s *Server) callTool(ctx context.Context, a core.Actor, params json.RawMessage) (any, *rpcError) {
	var req struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, &rpcError{codeInvalidParams, "the call is malformed"}
	}
	t, ok := s.tools[req.Name]
	if !ok {
		return nil, &rpcError{codeMethodNotFound, "no such tool: " + req.Name}
	}
	if len(req.Arguments) == 0 {
		req.Arguments = json.RawMessage("{}")
	}
	where := endpoint + " " + t.Name
	result, err := t.run(ctx, a, req.Arguments)
	if err != nil {
		return toolResult(true, errorText(core.Report(ctx, where, a, err))), nil
	}
	n, ok := result.(noted)
	if ok {
		result = n.result
	}
	body, err := withoutAvatars(result)
	if err != nil {
		core.Report(ctx, where, a, err)
		return nil, &rpcError{codeInternal, "the result could not be encoded"}
	}
	if ok {
		return toolResult(false, string(body), n.note), nil
	}
	return toolResult(false, string(body)), nil
}

type noted struct {
	result any
	note   string
}

func (t tool) run(ctx context.Context, a core.Actor, args json.RawMessage) (result any, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = core.Panicked(p)
		}
	}()
	return t.Call(ctx, a, args)
}

func withoutAvatars(result any) ([]byte, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	dropAvatars(v)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	err = enc.Encode(v)
	return bytes.TrimSpace(out.Bytes()), err
}

func dropAvatars(v any) {
	switch v := v.(type) {
	case map[string]any:
		delete(v, "avatar")
		for _, child := range v {
			dropAvatars(child)
		}
	case []any:
		for _, child := range v {
			dropAvatars(child)
		}
	}
}

func toolResult(isError bool, texts ...string) map[string]any {
	content := make([]map[string]any, 0, len(texts))
	for _, text := range texts {
		content = append(content, map[string]any{"type": "text", "text": text})
	}
	return map[string]any{"content": content, "isError": isError}
}

func errorText(e *core.Error) string {
	if e.Field != "" {
		return string(e.Code) + " (" + e.Field + "): " + e.Message
	}
	return e.Error()
}

func writeRPC(w http.ResponseWriter, res response) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(res)
}
