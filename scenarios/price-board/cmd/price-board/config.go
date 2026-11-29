package main

import (
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/Izmno/groundwork/conf"

	"github.com/Izmno/groundwork-tests/harness/faults"
)

// Config is the price-board configuration. Variables start with PRICE_.
type Config struct {
	HTTPAddr  string     `env:"HTTP_ADDR" default:":8080" desc:"Public API listen address"`
	AdminAddr string     `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (metrics, health, readiness, jobs, debug)"`
	LogLevel  slog.Level `desc:"Log level"`
	Replica   string     `default:"price-board" desc:"Replica name, used as the lock owner"`

	RedisAddr    string        `conf:"required" desc:"Redis host:port"`
	RedisTimeout time.Duration `default:"50ms" desc:"Read timeout for Redis on the request path"`
	PostgresDSN  string        `env:"POSTGRES_DSN" conf:"required,secret" desc:"Postgres connection string for the snapshot job"`

	RefreshInterval  time.Duration  `default:"2m" desc:"Interval between refresh runs"`
	RefreshTimeout   time.Duration  `default:"5m" desc:"Upper bound for one refresh run"`
	PageTimeout      time.Duration  `default:"9s" desc:"Timeout for one partner page request"`
	PageAttempts     int            `default:"3" desc:"Attempts per partner page"`
	RetryBackoff     time.Duration  `default:"500ms" desc:"Initial backoff between page attempts (doubles each time)"`
	LockTTL          time.Duration  `default:"30s" desc:"TTL of the Redis refresh lock; renewed while a refresh runs"`
	DataTTL          time.Duration  `default:"15m" desc:"TTL of station entries in Redis"`
	StaleAfter       time.Duration  `default:"10m" desc:"Data older than this is served with X-Stale: true"`
	SnapshotAt       TimeOfDay      `default:"02:00" desc:"Local time of day (HH:MM) of the nightly snapshot"`
	TZ               *time.Location `env:"TZ" default:"Europe/Brussels" desc:"IANA time zone for SnapshotAt"`
	PartnerURL       url.URL        `conf:"required" desc:"Base URL of the partner price API"`
	PartnerKey       string         `conf:"required,secret" desc:"Partner API key. Use PRICE_PARTNER_KEY_FILE so it can rotate"`
	LRUSize          int            `env:"LRU_SIZE" default:"10000" desc:"Entries kept in the in-process fallback cache"`
	ErrorLogInterval time.Duration  `default:"5s" desc:"Minimum interval between repeated error logs of the same kind"`

	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `default:"15s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `default:"0s" desc:"Wait between the shutdown request and stopping services"`

	Debug faults.Config `env:",inline"`
}

// TimeOfDay is a wall-clock time without a date, decoded from HH:MM.
type TimeOfDay struct{ Hour, Minute int }

func (t TimeOfDay) String() string { return fmt.Sprintf("%02d:%02d", t.Hour, t.Minute) }

func parseTimeOfDay(s string) (TimeOfDay, error) {
	var t TimeOfDay
	var extra string
	n, _ := fmt.Sscanf(s, "%d:%d%s", &t.Hour, &t.Minute, &extra)
	if n != 2 || len(s) != 5 {
		return TimeOfDay{}, fmt.Errorf("want HH:MM, got %q", s)
	}
	if t.Hour < 0 || t.Hour > 23 || t.Minute < 0 || t.Minute > 59 {
		return TimeOfDay{}, fmt.Errorf("%q is not a time of day (00:00 to 23:59)", s)
	}
	return t, nil
}

func parseLocation(s string) (*time.Location, error) {
	loc, err := time.LoadLocation(s)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q (want an IANA name such as Europe/Brussels)", s)
	}
	return loc, nil
}

// Next returns the first instant at or after now when the wall clock in loc
// reads t.
func (t TimeOfDay) Next(now time.Time, loc *time.Location) time.Time {
	local := now.In(loc)
	next := time.Date(local.Year(), local.Month(), local.Day(), t.Hour, t.Minute, 0, 0, loc)
	if next.Before(local) {
		next = time.Date(local.Year(), local.Month(), local.Day()+1, t.Hour, t.Minute, 0, 0, loc)
	}
	return next
}

var confOpts = []conf.Option{
	conf.Prefix("PRICE"),
	conf.Strict(),
	conf.WithDecoder(parseTimeOfDay),
	conf.WithDecoder(parseLocation),
}
