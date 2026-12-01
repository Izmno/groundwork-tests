// Package report collects check results and writes the run report in the
// format described on the Tests page.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

// Status is the outcome of a check. A Fail is a finding about groundwork or
// the service, not a broken test.
type Status string

const (
	Pass     Status = "Pass"
	Fail     Status = "Fail"
	Partial  Status = "Partial"
	Observed Status = "Observed" // no pass/fail expectation; behaviour recorded
	Error    Status = "Error"    // the harness could not run the check
	Skipped  Status = "Skipped"
)

// Verdict is the outcome for a suspect listed on the scenario pages.
type Verdict string

const (
	Confirmed    Verdict = "Confirmed"
	Refuted      Verdict = "Refuted"
	Inconclusive Verdict = "Inconclusive"
)

// Result is one check against one target.
type Result struct {
	ID       string        `json:"id"` // e.g. "C5" or "P2"
	Title    string        `json:"title"`
	Target   string        `json:"target"` // service name
	Status   Status        `json:"status"`
	Expected string        `json:"expected,omitempty"`
	Observed string        `json:"observed,omitempty"`
	Evidence []string      `json:"evidence,omitempty"` // log excerpts, timelines, load summaries
	Suspect  string        `json:"suspect,omitempty"`  // suspect text, when the check tests one
	Verdict  Verdict       `json:"verdict,omitempty"`
	Duration time.Duration `json:"duration_ns"`
}

// Report gathers results for one scenario run.
type Report struct {
	Scenario   string
	Groundwork string // module version or commit
	Started    time.Time

	mu      sync.Mutex
	results []Result
}

// New starts a report. The groundwork version is read from the build info
// when the test binary links groundwork.
func New(scenario string) *Report {
	r := &Report{Scenario: scenario, Started: time.Now()}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "github.com/Izmno/groundwork" {
				r.Groundwork = d.Version
			}
		}
	}
	return r
}

// GroundworkFromGoMod returns the groundwork version required by the
// go.mod at path, or "" when it cannot be read. Use it when the check
// binary does not link groundwork itself.
func GroundworkFromGoMod(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "require "))
		if len(f) >= 2 && f[0] == "github.com/Izmno/groundwork" {
			return f[1]
		}
	}
	return ""
}

// Add records a result.
func (r *Report) Add(res Result) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, res)
}

// Results returns a copy of the results, sorted by ID then target.
func (r *Report) Results() []Result {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := append([]Result(nil), r.results...)
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].ID != out[b].ID {
			return idLess(out[a].ID, out[b].ID)
		}
		return out[a].Target < out[b].Target
	})
	return out
}

func idLess(a, b string) bool {
	pa, na := splitID(a)
	pb, nb := splitID(b)
	if pa != pb {
		// Common checks (C) first.
		if pa == "C" {
			return true
		}
		if pb == "C" {
			return false
		}
		return pa < pb
	}
	return na < nb
}

func splitID(id string) (string, int) {
	i := strings.IndexFunc(id, func(r rune) bool { return r >= '0' && r <= '9' })
	if i < 0 {
		return id, 0
	}
	n := 0
	fmt.Sscanf(id[i:], "%d", &n)
	return id[:i], n
}

// Markdown renders the check results. The sections an agent writes (verdict,
// bugs, missing features, friction, ledger) are read from VERDICT.md,
// FINDINGS.md and LEDGER.md in dir when present; otherwise a placeholder
// points to report.md, which the Analyse step of a run writes (RUNBOOK.md).
func (r *Report) Markdown(scenarioDir string) string {
	var b strings.Builder
	date := r.Started.Format("2006-01-02")
	fmt.Fprintf(&b, "# Run %s: %s\n\n", date, r.Scenario)
	b.WriteString("## Summary\n\n")
	fmt.Fprintf(&b, "- Scenario: %s\n- groundwork: `%s`\n- Go: %s\n- Started: %s\n\n",
		r.Scenario, orDash(r.Groundwork), runtime.Version(), r.Started.UTC().Format(time.RFC3339))
	counts := map[Status]int{}
	for _, res := range r.Results() {
		counts[res.Status]++
	}
	fmt.Fprintf(&b, "Results: %d pass, %d fail, %d partial, %d observed, %d error, %d skipped.\n\n",
		counts[Pass], counts[Fail], counts[Partial], counts[Observed], counts[Error], counts[Skipped])
	b.WriteString(section(scenarioDir, "VERDICT.md", "_Verdict: written by the Analyse step in report.md._"))

	b.WriteString("## Check results\n\n")
	b.WriteString("| Check | Target | Status | Observed |\n| --- | --- | --- | --- |\n")
	for _, res := range r.Results() {
		fmt.Fprintf(&b, "| %s %s | %s | %s | %s |\n", res.ID, cell(res.Title), cell(res.Target), res.Status, cell(res.Observed))
	}
	b.WriteString("\n")
	for _, res := range r.Results() {
		fmt.Fprintf(&b, "### %s %s (%s)\n\n", res.ID, res.Title, res.Target)
		fmt.Fprintf(&b, "- **Status:** %s (took %s)\n", res.Status, res.Duration.Round(time.Millisecond))
		if res.Expected != "" {
			fmt.Fprintf(&b, "- **Expected:** %s\n", res.Expected)
		}
		if res.Observed != "" {
			fmt.Fprintf(&b, "- **Observed:** %s\n", res.Observed)
		}
		if res.Suspect != "" {
			fmt.Fprintf(&b, "- **Suspect:** %s **%s**\n", res.Suspect, orDash(string(res.Verdict)))
		}
		if len(res.Evidence) > 0 {
			b.WriteString("\n```text\n")
			for _, e := range res.Evidence {
				b.WriteString(strings.TrimRight(e, "\n"))
				b.WriteString("\n")
			}
			b.WriteString("```\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("## Suspects\n\n")
	any := false
	for _, res := range r.Results() {
		if res.Suspect == "" {
			continue
		}
		any = true
		fmt.Fprintf(&b, "- **%s (%s):** %s **%s**\n", res.ID, res.Target, res.Suspect, orDash(string(res.Verdict)))
	}
	if !any {
		b.WriteString("None tested.\n")
	}
	b.WriteString("\n")
	b.WriteString(section(scenarioDir, "FINDINGS.md", "## Bugs, missing features, friction\n\n_Written by the Analyse step in report.md._\n"))
	b.WriteString(section(scenarioDir, "LEDGER.md", "## Extra-code ledger\n\n_Written by the Analyse step in report.md._\n"))
	return b.String()
}

func section(dir, name, fallback string) string {
	if dir != "" {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return strings.TrimRight(string(data), "\n") + "\n\n"
		}
	}
	return fallback + "\n"
}

// OutDir is where a run's output goes: $GWT_OUT when set, otherwise
// out/<scenario> under repoRoot. Nothing in it is ever committed.
func OutDir(repoRoot, scenario string) string {
	if d := os.Getenv("GWT_OUT"); d != "" {
		return d
	}
	return filepath.Join(repoRoot, "out", scenario)
}

// Summary is the machine-readable form of a run's check results, written
// as results.json next to checks.md.
type Summary struct {
	Scenario   string         `json:"scenario"`
	Groundwork string         `json:"groundwork"`
	Go         string         `json:"go"`
	Started    time.Time      `json:"started"`
	Counts     map[Status]int `json:"counts"`
	Results    []Result       `json:"results"`
}

// Summary returns the results with their counts per status.
func (r *Report) Summary() Summary {
	res := r.Results()
	counts := map[Status]int{}
	for _, x := range res {
		counts[x.Status]++
	}
	return Summary{Scenario: r.Scenario, Groundwork: r.Groundwork, Go: runtime.Version(),
		Started: r.Started.UTC(), Counts: counts, Results: res}
}

// Write renders the check results to checks.md and results.json in the
// run's output directory (OutDir) and returns the path of checks.md.
// scenarioDir is passed to Markdown for any hand-written sections.
func (r *Report) Write(repoRoot, scenarioDir string) (string, error) {
	dir := OutDir(repoRoot, r.Scenario)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(r.Summary(), "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "results.json"), append(data, '\n'), 0o644); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "checks.md")
	return path, os.WriteFile(path, []byte(r.Markdown(scenarioDir)), 0o644)
}

func cell(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 160 {
		s = s[:157] + "..."
	}
	return s
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
