| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `PARTNER_HTTP_ADDR` | `string` |  |  | `:8080` | Listen address for the API and /control |
| `PARTNER_KEYS_FILE` | `string` | yes |  |  | File with the accepted API keys, one per line; re-read on every request |
| `PARTNER_STATIONS` | `int` |  |  | `3000` | Number of stations |
| `PARTNER_PAGE_SIZE` | `int` |  |  | `100` | Stations per page |
| `PARTNER_LATENCY_MIN` | `time.Duration` |  |  | `1s` | Minimum page latency |
| `PARTNER_LATENCY_MAX` | `time.Duration` |  |  | `8s` | Maximum page latency |
| `PARTNER_ERROR_RATE` | `float64` |  |  | `0` | Share of pages answered with 500 |
| `PARTNER_SLOW_RATE` | `float64` |  |  | `0` | Share of pages answered after SlowLatency |
| `PARTNER_SLOW_LATENCY` | `time.Duration` |  |  | `10s` | Latency of a slow page |
