package sentry

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// EnvelopeHeader is the first line of an envelope.
type EnvelopeHeader struct {
	EventID string `json:"event_id,omitempty"`
	DSN     string `json:"dsn,omitempty"`
	SentAt  string `json:"sent_at,omitempty"`
}

// ItemHeader precedes each item's payload.
type ItemHeader struct {
	Type        string `json:"type,omitempty"`
	Length      *int   `json:"length,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Filename    string `json:"filename,omitempty"`
	// AttachmentType is event.attachment (the default), event.minidump,
	// event.view_hierarchy, ... for "attachment" items.
	AttachmentType string `json:"attachment_type,omitempty"`
}

// Item is one envelope item: a header plus its raw payload bytes.
type Item struct {
	Header  ItemHeader
	Payload []byte
}

// Envelope is a parsed envelope: one header plus zero or more items.
type Envelope struct {
	Header EnvelopeHeader
	Items  []Item
}

// ErrTooLarge is returned when a (possibly decompressed) body exceeds the limit.
var ErrTooLarge = errors.New("payload too large")

// ReadBody reads r, transparently gunzipping when gzipped is true, and
// refuses to produce more than limit bytes (guarding against gzip bombs).
func ReadBody(r io.Reader, gzipped bool, limit int64) ([]byte, error) {
	if gzipped {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
		defer gz.Close()
		r = gz
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

// ParseEnvelope parses raw (already decompressed) envelope bytes.
func ParseEnvelope(data []byte) (*Envelope, error) {
	headerLine, rest := cutLine(data)
	env := &Envelope{}
	if headerLine = bytes.TrimSpace(headerLine); len(headerLine) > 0 {
		if err := json.Unmarshal(headerLine, &env.Header); err != nil {
			return nil, fmt.Errorf("envelope header: %w", err)
		}
	} else if len(rest) == 0 {
		return nil, errors.New("envelope: empty body")
	}

	for len(rest) > 0 {
		var line []byte
		line, rest = cutLine(rest)
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		var ih ItemHeader
		if err := json.Unmarshal(line, &ih); err != nil {
			return nil, fmt.Errorf("envelope item header: %w", err)
		}

		var payload []byte
		if ih.Length != nil {
			n := *ih.Length
			if n < 0 || n > len(rest) {
				return nil, fmt.Errorf("envelope item %q: declared length %d exceeds remaining body", ih.Type, n)
			}
			payload, rest = rest[:n], rest[n:]
			if len(rest) > 0 && rest[0] == '\n' {
				rest = rest[1:]
			}
		} else {
			payload, rest = cutLine(rest)
		}
		env.Items = append(env.Items, Item{Header: ih, Payload: payload})
	}
	return env, nil
}

// cutLine splits off the first line. Without a newline the whole input is the
// line (a final item need not be newline-terminated) and rest is empty.
func cutLine(data []byte) (line, rest []byte) {
	line, rest, _ = bytes.Cut(data, []byte{'\n'})
	return line, rest
}
