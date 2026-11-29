package faults

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Izmno/groundwork/app"
)

func TestFailEndpointShutsDownApp(t *testing.T) {
	a := app.New(app.WithoutSignals())
	in := Register(a, Config{Faults: true})
	done := make(chan error, 1)
	go func() { done <- a.Run(context.Background()) }()
	for a.State() != app.StateRunning {
		time.Sleep(10 * time.Millisecond)
	}
	rec := httptest.NewRecorder()
	in.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/debug/fail", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d", rec.Code)
	}
	select {
	case err := <-done:
		if err == nil || !errors.Is(err, err) {
			t.Fatalf("Run returned %v, want the injected failure", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("app did not shut down")
	}
}
