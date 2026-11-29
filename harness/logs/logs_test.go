package logs

import "testing"

func TestParse(t *testing.T) {
	raw := `{"time":"2026-11-29T09:00:00Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:00:01Z","level":"INFO","msg":"starting","service":"worker"}
{"time":"2026-11-29T09:00:02Z","level":"ERROR","msg":"service failure","err":"x","stack":"goroutine 1 [running]:\nmain.go:12"}
panic: boom
goroutine 7 [running]:
`
	es := Parse(raw)
	if len(es) != 5 {
		t.Fatalf("got %d entries", len(es))
	}
	if got := Services(es, "starting"); len(got) != 2 || got[0] != "api" || got[1] != "worker" {
		t.Fatalf("services %v", got)
	}
	if !StackInJSON(es) {
		t.Error("stack not found")
	}
	if !RawCrash(es) {
		t.Error("crash not found")
	}
	if l := Leaks(raw, []string{"boom", "absent"}); len(l) != 1 || l[0] != "boom" {
		t.Errorf("leaks %v", l)
	}
}
