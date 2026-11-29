package common

import (
	"context"
	"net/http"
	"time"

	"github.com/Izmno/groundwork-tests/harness/load"
)

type loadResult = load.Result

func runLoad(ctx context.Context, tg Target) *load.Result {
	if tg.LoadURL == "" {
		return &load.Result{}
	}
	return load.Run(ctx, load.Config{
		Rate:    50,
		Timeout: 10 * time.Second,
		Request: func(ctx context.Context, _ int) (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, tg.LoadURL, nil)
			if err != nil {
				return nil, err
			}
			for k, v := range tg.LoadHeader {
				req.Header[k] = v
			}
			return req, nil
		},
	})
}
