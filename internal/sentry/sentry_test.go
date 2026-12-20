package sentry

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestEventParsing_NonStringTags(t *testing.T) {
	cases := map[string]string{
		"object": `{"event_id":"a","tags":{"env":"prod","retry":3,"debug":true,"gone":null}}`,
		"pairs":  `{"event_id":"a","tags":[["env","prod"],["retry",3],["debug",true],["gone",null]]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			var ev Event
			if err := json.Unmarshal([]byte(raw), &ev); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if ev.Tags["env"] != "prod" || ev.Tags["retry"] != "3" || ev.Tags["debug"] != "true" {
				t.Errorf("tags = %v", ev.Tags)
			}
			if _, ok := ev.Tags["gone"]; ok {
				t.Errorf("null tag kept: %v", ev.Tags)
			}
		})
	}

	var ev Event
	if err := json.Unmarshal([]byte(`{"event_id":"a","tags":"bogus"}`), &ev); err != nil {
		t.Fatalf("bad tags should not drop the event: %v", err)
	}
}

func TestEventParsing_FullPayload(t *testing.T) {
	raw := `{
		"event_id": "fc6405785a214844b34bc9730722d37e",
		"timestamp": "2026-08-28T10:15:30.123456Z",
		"platform": "python",
		"level": "error",
		"message": "Custom event message",
		"tags": [["env", "production"], ["version", "2.1"]],
		"user": {"id": 42, "email": "user@test.com"},
		"request": {"method": "POST", "url": "https://api.example.com/items", "query_string": [["a","1"]]},
		"breadcrumbs": [
			{"timestamp": 1724836530.12, "category": "auth", "message": "ok"},
			{"timestamp": "2026-08-28T10:15:29Z", "category": "db", "message": "q"}
		],
		"exception": [{
			"type": "KeyError", "value": "'item_id'",
			"mechanism": {"type": "generic", "handled": false},
			"stacktrace": {"frames": [{"filename": "app/service.py", "function": "get_item", "lineno": 45,
				"context_line": "    return data['item_id']", "pre_context": ["a", "b"], "post_context": ["c"], "in_app": true}]}
		}]
	}`
	var ev Event
	if err := json.Unmarshal([]byte(raw), &ev); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ev.Tags["env"] != "production" || ev.Tags["version"] != "2.1" {
		t.Errorf("tags = %v", ev.Tags)
	}
	if ev.MessageText() != "Custom event message" {
		t.Errorf("message = %q", ev.MessageText())
	}
	if ev.Breadcrumbs == nil || len(ev.Breadcrumbs.Values) != 2 {
		t.Fatalf("breadcrumbs = %v", ev.Breadcrumbs)
	}
	if ev.Breadcrumbs.Values[0].Time().IsZero() || ev.Breadcrumbs.Values[1].Time().IsZero() {
		t.Error("breadcrumb timestamps should parse")
	}
	exc := ev.LastException()
	if exc == nil || exc.Type != "KeyError" || *exc.Mechanism.Handled {
		t.Fatalf("exception = %+v", exc)
	}
	if got := ev.Title(); got != "KeyError: 'item_id'" {
		t.Errorf("title = %q", got)
	}
	if ev.Time().IsZero() {
		t.Error("event timestamp should parse")
	}
}

func TestGroupKey(t *testing.T) {
	frames := []Frame{
		{Module: "app", Function: "handler", InApp: true},
		{Module: "lib", Function: "inner"},
	}
	cases := []struct {
		name string
		ev   Event
		want string
	}{
		{"fingerprint wins", Event{Fingerprint: []string{"a", "b"}, Transaction: "x"}, "fp:a\x00b"},
		{"innermost in-app frame", Event{Exception: &ExceptionContainer{Values: []Exception{{Type: "E", Value: "v1", Stacktrace: &Stacktrace{Frames: frames}}}}}, "exc:E\x00app\x00handler"},
		{"exception without frames", Event{Exception: &ExceptionContainer{Values: []Exception{{Type: "E", Value: "v"}}}}, "exc:E\x00v"},
		{"message", Event{Logger: "root", Message: &Message{Formatted: "hi"}}, "msg:root\x00hi"},
		{"transaction", Event{Transaction: "/api"}, "txn:/api"},
		{"nothing", Event{}, ""},
	}
	for _, tc := range cases {
		if got := tc.ev.GroupKey(); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestParseEnvelope(t *testing.T) {
	raw := `{"event_id":"9ec7","dsn":"http://public@localhost:9000/1"}
{"type":"session","length":15}
{"started":"1"}
{"type":"event"}
{"message":"Test message from SDK"}
`
	env, err := ParseEnvelope([]byte(raw))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if env.Header.EventID != "9ec7" || len(env.Items) != 2 {
		t.Fatalf("env = %+v", env)
	}
	if string(env.Items[0].Payload) != `{"started":"1"}` {
		t.Errorf("item 0 payload = %q", env.Items[0].Payload)
	}
	if string(env.Items[1].Payload) != `{"message":"Test message from SDK"}` {
		t.Errorf("item 1 payload = %q", env.Items[1].Payload)
	}
}

// The JavaScript SDK does not newline-terminate the final item payload.
func TestParseEnvelope_NoTrailingNewline(t *testing.T) {
	env, err := ParseEnvelope([]byte("{\"event_id\":\"x\"}\n{\"type\":\"event\"}\n{\"message\":\"last\"}"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(env.Items) != 1 || string(env.Items[0].Payload) != `{"message":"last"}` {
		t.Fatalf("items = %+v", env.Items)
	}
	header, err := ParseEnvelope([]byte(`{"event_id":"only-header"}`))
	if err != nil || header.Header.EventID != "only-header" || len(header.Items) != 0 {
		t.Fatalf("header-only: %+v %v", header, err)
	}
}

func TestParseEnvelope_BadLength(t *testing.T) {
	if _, err := ParseEnvelope([]byte("{}\n{\"type\":\"event\",\"length\":999}\n{}")); err == nil {
		t.Fatal("expected error for oversize declared length")
	}
}

func TestReadBody_GzipAndLimit(t *testing.T) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	gw.Write([]byte(strings.Repeat("x", 100)))
	gw.Close()
	compressed := buf.Bytes()

	data, err := ReadBody(bytes.NewReader(compressed), true, 1000)
	if err != nil || len(data) != 100 {
		t.Fatalf("got %d bytes, err %v", len(data), err)
	}
	if _, err := ReadBody(bytes.NewReader(compressed), true, 50); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
}
