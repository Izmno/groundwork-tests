package report

import (
	"encoding/json"
	"os"
	"path/filepath"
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

func TestWriteGoesToOutDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GWT_OUT", dir)
	r := New("demo")
	r.Add(Result{ID: "C1", Title: "clean stop", Target: "api", Status: Pass})
	r.Add(Result{ID: "P1", Title: "sigterm", Target: "api", Status: Fail})
	path, err := r.Write(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "checks.md") {
		t.Fatalf("checks.md at %s", path)
	}
	data, err := os.ReadFile(filepath.Join(dir, "results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s Summary
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	if s.Counts[Pass] != 1 || s.Counts[Fail] != 1 || len(s.Results) != 2 || s.Results[0].ID != "C1" {
		t.Fatalf("bad summary: %+v", s)
	}
}

func TestOutDirDefault(t *testing.T) {
	t.Setenv("GWT_OUT", "")
	if d := OutDir("/repo", "demo"); d != "/repo/out/demo" {
		t.Fatalf("got %s", d)
	}
}
