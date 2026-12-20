// Package sentry models the subset of the Sentry wire protocol this server
// needs: the event payload schema (https://develop.sentry.dev/sdk/event-payloads/)
// and the envelope transport format (https://develop.sentry.dev/sdk/envelopes/).
package sentry

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Event is a single Sentry error, message or transaction event.
type Event struct {
	EventID     string          `json:"event_id"`
	Type        string          `json:"type,omitempty"`
	Timestamp   json.RawMessage `json:"timestamp,omitempty"` // float seconds or RFC3339 string
	Platform    string          `json:"platform,omitempty"`
	Level       string          `json:"level,omitempty"`
	Logger      string          `json:"logger,omitempty"`
	Transaction string          `json:"transaction,omitempty"`
	Culprit     string          `json:"culprit,omitempty"`
	ServerName  string          `json:"server_name,omitempty"`
	Release     string          `json:"release,omitempty"`
	Dist        string          `json:"dist,omitempty"`
	Environment string          `json:"environment,omitempty"`

	Message     *Message             `json:"message,omitempty"`
	LogEntry    *Message             `json:"logentry,omitempty"`
	Exception   *ExceptionContainer  `json:"exception,omitempty"`
	Breadcrumbs *BreadcrumbContainer `json:"breadcrumbs,omitempty"`
	Threads     json.RawMessage      `json:"threads,omitempty"`
	Request     *Request             `json:"request,omitempty"`
	User        *User                `json:"user,omitempty"`
	SDK         *SDK                 `json:"sdk,omitempty"`
	Contexts    map[string]any       `json:"contexts,omitempty"`
	Tags        TagSet               `json:"tags,omitempty"`
	Extra       map[string]any       `json:"extra,omitempty"`
	Fingerprint []string             `json:"fingerprint,omitempty"`
	Modules     map[string]string    `json:"modules,omitempty"`
}

// Message is sent either as a bare string (older SDKs) or as a structured
// object (newer SDKs). It always marshals in the structured form.
type Message struct {
	Formatted string `json:"formatted,omitempty"`
	Message   string `json:"message,omitempty"`
	Params    []any  `json:"params,omitempty"`
}

func (m *Message) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		m.Formatted = s
		return nil
	}
	type alias Message
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*m = Message(a)
	return nil
}

// Text returns the best human-readable rendering of the message.
func (m *Message) Text() string {
	if m == nil {
		return ""
	}
	if m.Formatted != "" {
		return m.Formatted
	}
	return m.Message
}

// MessageText checks both encodings SDKs use for an event's message:
// capture_message sends "message", logging integrations send "logentry".
func (e *Event) MessageText() string {
	if e == nil {
		return ""
	}
	if t := e.Message.Text(); t != "" {
		return t
	}
	return e.LogEntry.Text()
}

// TagSet accepts an object map or an array of [key, value] pairs. SDKs do
// not always send string values (numbers, booleans, null are common), so
// values are stringified. Unrecognised shapes yield no tags rather than an
// error: malformed tags must never cause the whole event to be dropped.
type TagSet map[string]string

func (t *TagSet) UnmarshalJSON(data []byte) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err == nil {
		m := make(map[string]string, len(obj))
		for k, v := range obj {
			if s, ok := tagValue(v); ok {
				m[k] = s
			}
		}
		*t = m
		return nil
	}
	var pairs [][]json.RawMessage
	if err := json.Unmarshal(data, &pairs); err == nil {
		m := make(map[string]string, len(pairs))
		for _, p := range pairs {
			if len(p) != 2 {
				continue
			}
			k, ok := tagValue(p[0])
			if !ok || k == "" {
				continue
			}
			if v, ok := tagValue(p[1]); ok {
				m[k] = v
			}
		}
		*t = m
		return nil
	}
	*t = nil
	return nil
}

// tagValue renders a JSON tag value as a string. null is skipped.
func tagValue(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, true
	}
	return string(raw), true // number, bool, or nested JSON as compact text
}

type ExceptionContainer struct {
	Values []Exception `json:"values,omitempty"`
}

// UnmarshalJSON accepts both a bare array and the {"values": [...]} form.
func (c *ExceptionContainer) UnmarshalJSON(data []byte) error {
	return unmarshalValues(data, &c.Values)
}

type Exception struct {
	Type       string      `json:"type,omitempty"`
	Value      string      `json:"value,omitempty"`
	Module     string      `json:"module,omitempty"`
	ThreadID   json.Number `json:"thread_id,omitempty"`
	Stacktrace *Stacktrace `json:"stacktrace,omitempty"`
	Mechanism  *Mechanism  `json:"mechanism,omitempty"`
}

type Mechanism struct {
	Type        string      `json:"type,omitempty"`
	Handled     *bool       `json:"handled,omitempty"`
	Source      string      `json:"source,omitempty"`
	ExceptionID json.Number `json:"exception_id,omitempty"`
}

type Stacktrace struct {
	Frames []Frame `json:"frames,omitempty"`
}

type Frame struct {
	Filename    string          `json:"filename,omitempty"`
	AbsPath     string          `json:"abs_path,omitempty"`
	Function    string          `json:"function,omitempty"`
	Module      string          `json:"module,omitempty"`
	Lineno      int             `json:"lineno,omitempty"`
	Colno       int             `json:"colno,omitempty"`
	ContextLine string          `json:"context_line,omitempty"`
	PreContext  []string        `json:"pre_context,omitempty"`
	PostContext []string        `json:"post_context,omitempty"`
	InApp       bool            `json:"in_app,omitempty"`
	Vars        json.RawMessage `json:"vars,omitempty"`
}

type BreadcrumbContainer struct {
	Values []Breadcrumb `json:"values,omitempty"`
}

func (c *BreadcrumbContainer) UnmarshalJSON(data []byte) error {
	return unmarshalValues(data, &c.Values)
}

type Breadcrumb struct {
	Timestamp json.RawMessage `json:"timestamp,omitempty"`
	Type      string          `json:"type,omitempty"`
	Category  string          `json:"category,omitempty"`
	Level     string          `json:"level,omitempty"`
	Message   string          `json:"message,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// Time parses the breadcrumb timestamp (float seconds or RFC3339).
func (b *Breadcrumb) Time() time.Time {
	if b == nil {
		return time.Time{}
	}
	return parseTimestamp(b.Timestamp)
}

type Request struct {
	URL         string          `json:"url,omitempty"`
	Method      string          `json:"method,omitempty"`
	QueryString json.RawMessage `json:"query_string,omitempty"` // string, or [[k,v]] pairs in some SDKs
	Headers     json.RawMessage `json:"headers,omitempty"`
	Data        json.RawMessage `json:"data,omitempty"`
}

type User struct {
	ID        json.RawMessage `json:"id,omitempty"` // string or number depending on the SDK
	Email     string          `json:"email,omitempty"`
	Username  string          `json:"username,omitempty"`
	IPAddress string          `json:"ip_address,omitempty"`
}

type SDK struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

// Time parses the event timestamp (float seconds or RFC3339).
func (e *Event) Time() time.Time {
	if e == nil {
		return time.Time{}
	}
	return parseTimestamp(e.Timestamp)
}

// GroupKey returns a stable string identifying the issue this event belongs
// to, so repeated occurrences collapse into one entry with a running count
// (mirroring Sentry's issue grouping). Empty means "don't group".
func (e *Event) GroupKey() string {
	if e == nil {
		return ""
	}
	if len(e.Fingerprint) > 0 {
		return "fp:" + strings.Join(e.Fingerprint, "\x00")
	}
	if exc := e.LastException(); exc != nil {
		if exc.Stacktrace != nil && len(exc.Stacktrace.Frames) > 0 {
			frames := exc.Stacktrace.Frames
			target := &frames[len(frames)-1]
			for i := len(frames) - 1; i >= 0; i-- {
				if frames[i].InApp {
					target = &frames[i]
					break
				}
			}
			return fmt.Sprintf("exc:%s\x00%s\x00%s", exc.Type, target.Module, target.Function)
		}
		return fmt.Sprintf("exc:%s\x00%s", exc.Type, exc.Value)
	}
	if msg := e.MessageText(); msg != "" {
		return "msg:" + e.Logger + "\x00" + msg
	}
	if e.Transaction != "" {
		return "txn:" + e.Transaction
	}
	if e.Culprit != "" {
		return "culprit:" + e.Culprit
	}
	return ""
}

// LastException returns the outermost (last-reported) exception, or nil.
func (e *Event) LastException() *Exception {
	if e == nil || e.Exception == nil || len(e.Exception.Values) == 0 {
		return nil
	}
	return &e.Exception.Values[len(e.Exception.Values)-1]
}

// Title is the one-line summary shown in lists and the console.
func (e *Event) Title() string {
	if e == nil {
		return ""
	}
	if exc := e.LastException(); exc != nil {
		switch {
		case exc.Type != "" && exc.Value != "":
			return exc.Type + ": " + exc.Value
		case exc.Type != "":
			return exc.Type
		case exc.Value != "":
			return exc.Value
		default:
			return "<unhandled exception>"
		}
	}
	if msg := e.MessageText(); msg != "" {
		return msg
	}
	return e.Transaction
}

func unmarshalValues[T any](data []byte, dst *[]T) error {
	if len(data) == 0 || string(data) == "null" {
		return nil
	}
	if err := json.Unmarshal(data, dst); err == nil {
		return nil
	}
	var wrapped struct {
		Values []T `json:"values"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return err
	}
	*dst = wrapped.Values
	return nil
}

func parseTimestamp(raw json.RawMessage) time.Time {
	if len(raw) == 0 {
		return time.Time{}
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
		// Some SDKs omit the timezone suffix; Sentry treats those as UTC.
		if t, err := time.Parse("2006-01-02T15:04:05.999999999", s); err == nil {
			return t.UTC()
		}
		return time.Time{}
	}
	if f, err := strconv.ParseFloat(string(raw), 64); err == nil {
		return time.Unix(0, int64(f*float64(time.Second)))
	}
	return time.Time{}
}
