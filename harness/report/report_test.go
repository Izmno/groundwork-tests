package report

import (
	"strings"
	"testing"
)

func TestMarkdownOrdersCommonChecksFirst(t *testing.T) {
	r := New("demo")
	r.Add(Result{ID: "P2", Title: "export", Target: "api", Status: Fail})
	r.Add(Result{ID: "C10", Title: "late", Target: "api", Status: Pass})
	r.Add(Result{ID: "C2", Title: "config", Target: "api", Status: Pass, Suspect: "s", Verdict: Refuted})
	md := r.Markdown("")
	i2, i10, ip := strings.Index(md, "| C2 "), strings.Index(md, "| C10 "), strings.Index(md, "| P2 ")
	if !(i2 < i10 && i10 < ip) {
		t.Fatalf("bad order: C2=%d C10=%d P2=%d", i2, i10, ip)
	}
	if !strings.Contains(md, "1 fail") || !strings.Contains(md, "**Refuted**") {
		t.Fatal(md)
	}
}

func TestGroundworkFromGoMod(t *testing.T) {
	if v := GroundworkFromGoMod("../go.mod"); !strings.HasPrefix(v, "v0.0.0-") {
		t.Fatalf("got %q", v)
	}
}
