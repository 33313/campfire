package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

type typeNames []string

func (n *typeNames) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*n = typeNames{node.Value}
		return nil
	}
	return node.Decode((*[]string)(n))
}

type schema struct {
	Ref        string             `yaml:"$ref"`
	Type       typeNames          `yaml:"type"`
	Properties map[string]*schema `yaml:"properties"`
	Required   []string           `yaml:"required"`
	ReadOnly   bool               `yaml:"readOnly"`
	Values     *schema            `yaml:"additionalProperties"`
	Items      *schema            `yaml:"items"`
	Enum       []string           `yaml:"enum"`
	AllOf      []*schema          `yaml:"allOf"`
	OneOf      []*schema          `yaml:"oneOf"`
}

type message struct {
	Ref     string `yaml:"$ref"`
	Content map[string]struct {
		Schema *schema `yaml:"schema"`
		Event  *schema `yaml:"x-event-schema"`
	} `yaml:"content"`
}

func (m message) json() *schema { return m.Content["application/json"].Schema }

type operation struct {
	ID        string             `yaml:"operationId"`
	Request   message            `yaml:"requestBody"`
	Responses map[string]message `yaml:"responses"`
}

type definition struct {
	operations map[string]operation
	schemas    map[string]*schema
}

var apiDefinition = sync.OnceValue(func() definition {
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		panic(err)
	}
	var doc struct {
		Paths      map[string]map[string]yaml.Node
		Components struct {
			Schemas   map[string]*schema
			Responses map[string]message
		}
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		panic(err)
	}
	d := definition{operations: map[string]operation{}, schemas: doc.Components.Schemas}
	for path, entry := range doc.Paths {
		for method, node := range entry {
			var op operation
			if node.Kind != yaml.MappingNode {
				continue
			}
			if err := node.Decode(&op); err != nil {
				panic(fmt.Errorf("%s %s: %w", method, path, err))
			}
			for status, m := range op.Responses {
				if name, ok := strings.CutPrefix(m.Ref, "#/components/responses/"); ok {
					op.Responses[status] = doc.Components.Responses[name]
				}
			}
			d.operations[strings.ToUpper(method)+" "+path] = op
		}
	}
	return d
})

func (d definition) resolve(s *schema) *schema {
	for s.Ref != "" {
		next := d.schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
		if next == nil {
			panic("no schema at " + s.Ref)
		}
		s = next
	}
	if len(s.AllOf) == 0 {
		return s
	}
	all := schema{Type: typeNames{"object"}, Properties: map[string]*schema{}}
	for _, part := range append(slices.Clone(s.AllOf), &schema{Properties: s.Properties, Required: s.Required}) {
		part = d.resolve(part)
		maps.Copy(all.Properties, part.Properties)
		all.Required = append(all.Required, part.Required...)
	}
	return &all
}

type check struct {
	definition
	request bool
	seen    map[*schema]bool
}

func (c check) either(s *schema, try func(*schema) []string) []string {
	var closest []string
	for i, option := range s.OneOf {
		wrong := try(option)
		if len(wrong) == 0 {
			c.seen[option] = true
			return nil
		}
		if i == 0 || len(wrong) < len(closest) {
			closest = wrong
		}
	}
	return closest
}

func (c check) fields(t reflect.Type, v reflect.Value, visit func(name string, optional bool, t reflect.Type, v reflect.Value)) {
	for i := range t.NumField() {
		f := t.Field(i)
		var value reflect.Value
		if v.IsValid() {
			value = v.Field(i)
		}
		tag := f.Tag.Get("json")
		if f.Anonymous && tag == "" {
			c.fields(f.Type, value, visit)
			continue
		}
		if !f.IsExported() || tag == "-" {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if name == "" {
			name = f.Name
		}
		visit(name, strings.Contains(options, "omit"), f.Type, value)
	}
}

var goTime = reflect.TypeFor[time.Time]()

func (c check) shape(at string, s *schema, t reflect.Type, v reflect.Value) []string {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Interface {
		if v.IsValid() {
			v = v.Elem()
		}
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		} else if v.IsValid() {
			t = v.Type()
		} else {
			return []string{at + ": the server's type is unknown"}
		}
	}
	s = c.resolve(s)
	if len(s.OneOf) > 0 {
		return c.either(s, func(option *schema) []string { return c.shape(at, option, t, v) })
	}
	name := map[reflect.Kind]string{reflect.String: "string", reflect.Bool: "boolean", reflect.Int: "integer",
		reflect.Int64: "integer", reflect.Slice: "array", reflect.Map: "object", reflect.Struct: "object"}[t.Kind()]
	if t == goTime {
		name = "string"
	}
	if !slices.Contains(s.Type, name) {
		return []string{fmt.Sprintf("%s: defined as %v, the server has %s", at, s.Type, t)}
	}
	switch {
	case t.Kind() == reflect.Slice:
		if s.Items == nil {
			return []string{at + ": the definition has no items"}
		}
		return c.shape(at+"[]", s.Items, t.Elem(), reflect.Value{})
	case t.Kind() == reflect.Map && s.Values != nil:
		return c.shape(at+"{}", s.Values, t.Elem(), reflect.Value{})
	case t.Kind() == reflect.Map:
		var wrong []string
		if !v.IsValid() {
			return []string{at + ": missing map value schema"}
		}
		for _, key := range v.MapKeys() {
			if p := s.Properties[key.String()]; p == nil {
				wrong = append(wrong, at+"."+key.String()+": missing from the definition")
			} else {
				c.seen[p] = true
				wrong = append(wrong, c.shape(at+"."+key.String(), p, t.Elem(), v.MapIndex(key))...)
			}
		}
		return wrong
	case t.Kind() == reflect.Struct && t != goTime:
		return c.structure(at, s, t, v)
	}
	return nil
}

func (c check) structure(at string, s *schema, t reflect.Type, v reflect.Value) []string {
	var wrong []string
	left := maps.Clone(s.Properties)
	c.fields(t, v, func(name string, optional bool, t reflect.Type, v reflect.Value) {
		if c.request {
			for documented := range left {
				if strings.EqualFold(documented, name) {
					name = documented
				}
			}
		}
		p := left[name]
		if p == nil {
			wrong = append(wrong, at+"."+name+": missing from the definition")
			return
		}
		delete(left, name)
		c.seen[p] = true
		if required := slices.Contains(s.Required, name); !c.request && required == optional {
			wrong = append(wrong, fmt.Sprintf("%s.%s: required is %t, but the server leaves it out when empty: %t", at, name, required, optional))
		}
		wrong = append(wrong, c.shape(at+"."+name, p, t, v)...)
	})
	for name := range left {
		wrong = append(wrong, at+"."+name+": defined, but the server doesn't have it")
	}
	return wrong
}

func (c check) value(at string, s *schema, v any) []string {
	s = c.resolve(s)
	if len(s.OneOf) > 0 {
		return c.either(s, func(option *schema) []string { return c.value(at, option, v) })
	}
	var wrong []string
	switch v := v.(type) {
	case nil:
		if !c.request && !slices.Contains(s.Type, "null") {
			wrong = append(wrong, at+": null")
		}
	case string:
		if s.Enum != nil && !slices.Contains(s.Enum, v) {
			wrong = append(wrong, fmt.Sprintf("%s: %q is not one of %q", at, v, s.Enum))
		}
	case []any:
		if s.Items == nil {
			return []string{at + ": missing array item schema"}
		}
		for i, item := range v {
			wrong = append(wrong, c.value(fmt.Sprintf("%s[%d]", at, i), s.Items, item)...)
		}
	case map[string]any:
		for _, name := range s.Required {
			if p := s.Properties[name]; p == nil {
				wrong = append(wrong, at+"."+name+": required, but not defined")
			} else if _, ok := v[name]; !ok && !(c.request && p.ReadOnly) {
				wrong = append(wrong, at+"."+name+": required, but absent")
			}
		}
		for name, item := range v {
			if p := s.Properties[name]; p != nil {
				wrong = append(wrong, c.value(at+"."+name, p, item)...)
			}
		}
	}
	return wrong
}

type watcher struct {
	definition
	t      *testing.T
	mu     sync.Mutex
	seen   map[*schema]bool
	called map[string]bool
}

func newWatcher(t *testing.T) *watcher {
	return &watcher{definition: apiDefinition(), t: t, seen: map[*schema]bool{}, called: map[string]bool{}}
}

func (w *watcher) compare(at string, s *schema, body any, raw []byte, request bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if s == nil {
		w.t.Errorf("missing schema for %s", at)
		return
	}
	c := check{w.definition, request, w.seen}
	w.seen[s] = true
	wrong := c.shape(at, s, reflect.TypeOf(body), reflect.ValueOf(body))
	if raw == nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			w.t.Errorf("%s: %v", at, err)
			return
		}
	}
	var value any
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&value); err != nil {
		w.t.Errorf("%s: %v", at, err)
		return
	}
	for _, problem := range append(wrong, c.value(at, s, value)...) {
		w.t.Errorf("api/openapi.yaml: %s", problem)
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func (w *watcher) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/stream" {
			next.ServeHTTP(rw, r)
			return
		}
		var sent bytes.Buffer
		var sentBody any
		r = r.WithContext(context.WithValue(r.Context(), inspectorKey{}, inspector(func(part string, body any) {
			op, known := w.operations[r.Pattern]
			switch {
			case !known:
			case part == "request":
				sentBody = body
			case part == "error":
				w.compare(op.ID+" error", &schema{Ref: "#/components/schemas/ErrorBody"}, body, nil, false)
			case op.Responses["200"].json() == nil:
				w.t.Errorf("api/openapi.yaml: %s answers with JSON that is missing from the definition", op.ID)
			default:
				w.compare(op.ID+" response", op.Responses["200"].json(), body, nil, false)
			}
		})))
		r.Body = struct {
			io.Reader
			io.Closer
		}{io.TeeReader(r.Body, &sent), r.Body}
		out := &statusRecorder{rw, http.StatusOK}
		next.ServeHTTP(out, r)

		op, known := w.operations[r.Pattern]
		if !known || out.status >= http.StatusMultipleChoices {
			return
		}
		w.mu.Lock()
		w.called[op.ID] = true
		w.mu.Unlock()
		if _, ok := op.Responses[strconv.Itoa(out.status)]; !ok {
			w.t.Errorf("api/openapi.yaml: %s answered %d, which is missing from the definition", op.ID, out.status)
		}
		if sentBody == nil {
			return
		}
		if s := op.Request.json(); s == nil {
			w.t.Errorf("api/openapi.yaml: %s reads a JSON body that is missing from the definition", op.ID)
		} else {
			w.compare(op.ID+" request", s, sentBody, sent.Bytes(), true)
		}
	})
}

func (w *watcher) unseen() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	c := check{definition: w.definition}
	var out []string
	visited := map[*schema]bool{}
	var walk func(at string, s *schema)
	walk = func(at string, s *schema) {
		s = c.resolve(s)
		if visited[s] {
			return
		}
		visited[s] = true
		for name, p := range s.Properties {
			if !w.seen[p] {
				out = append(out, at+"."+name)
			}
			walk(at+"."+name, p)
		}
		for i, option := range s.OneOf {
			if !w.seen[option] {
				out = append(out, fmt.Sprintf("%s, option %d", at, i+1))
			}
			walk(at, option)
		}
		if s.Items != nil {
			walk(at+"[]", s.Items)
		}
	}
	for _, op := range w.operations {
		if !w.called[op.ID] {
			out = append(out, op.ID)
		}
		for part, s := range map[string]*schema{"event": op.Responses["200"].Content["text/event-stream"].Event, "request": op.Request.json(), "response": op.Responses["200"].json()} {
			if s == nil {
				continue
			}
			if !w.seen[s] {
				out = append(out, op.ID+" "+part)
			}
			walk(op.ID+" "+part, s)
		}
	}
	slices.Sort(out)
	return out
}
