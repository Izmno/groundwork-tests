// Package logs parses the JSON log lines of a service. Lines that are not
// JSON (a Go crash dump on stderr, for example) are kept as raw entries.
package logs

import (
	"bufio"
	"encoding/json"
	"strings"
	"time"
)

// Entry is one log line.
type Entry struct {
	Time  time.Time
	Level string
	Msg   string
	Attrs map[string]any
	Raw   string
	JSON  bool
}

// Str returns attribute k as a string ("" if absent).
func (e Entry) Str(k string) string {
	v, ok := e.Attrs[k]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Parse splits raw output into entries.
func Parse(raw string) []Entry {
	var out []Entry
	sc := bufio.NewScanner(strings.NewReader(raw))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		e := Entry{Raw: line}
		var m map[string]any
		if strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &m) == nil {
			e.JSON = true
			e.Attrs = m
			if s, ok := m["msg"].(string); ok {
				e.Msg = s
			}
			if s, ok := m["level"].(string); ok {
				e.Level = s
			}
			if s, ok := m["time"].(string); ok {
				e.Time, _ = time.Parse(time.RFC3339Nano, s)
			}
		}
		out = append(out, e)
	}
	return out
}

// Find returns entries whose message equals msg.
func Find(es []Entry, msg string) []Entry {
	var out []Entry
	for _, e := range es {
		if e.Msg == msg {
			out = append(out, e)
		}
	}
	return out
}

// Has reports whether any entry has message msg.
func Has(es []Entry, msg string) bool { return len(Find(es, msg)) > 0 }

// Services returns the "service" attribute of entries with message msg,
// in order. groundwork logs "starting" and "stopping" this way.
func Services(es []Entry, msg string) []string {
	var out []string
	for _, e := range Find(es, msg) {
		out = append(out, e.Str("service"))
	}
	return out
}

// StackInJSON reports whether a JSON entry carries a Go stack trace in any
// attribute (groundwork logs PanicError stacks under "stack").
func StackInJSON(es []Entry) bool {
	for _, e := range es {
		if !e.JSON {
			continue
		}
		for _, v := range e.Attrs {
			if s, ok := v.(string); ok && looksLikeStack(s) {
				return true
			}
		}
	}
	return false
}

// RawCrash reports whether the output contains a non-JSON Go crash dump.
func RawCrash(es []Entry) bool {
	for _, e := range es {
		if !e.JSON && (strings.HasPrefix(e.Raw, "panic: ") || strings.HasPrefix(e.Raw, "goroutine ")) {
			return true
		}
	}
	return false
}

func looksLikeStack(s string) bool {
	return strings.Contains(s, "goroutine ") && strings.Contains(s, ".go:")
}

// Leaks returns the secrets that appear anywhere in raw.
func Leaks(raw string, secrets []string) []string {
	var out []string
	for _, s := range secrets {
		if s != "" && strings.Contains(raw, s) {
			out = append(out, s)
		}
	}
	return out
}

// NonJSON returns the raw lines that are not JSON.
func NonJSON(es []Entry) []string {
	var out []string
	for _, e := range es {
		if !e.JSON {
			out = append(out, e.Raw)
		}
	}
	return out
}
