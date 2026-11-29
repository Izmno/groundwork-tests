package platform

import (
	"log/slog"
	"os"
	"time"

	"github.com/Izmno/groundwork/app"
)

// Lifecycle is the part of every config that tunes the App.
type Lifecycle struct {
	LogLevel     slog.Level    `desc:"Log level"`
	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `default:"15s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `default:"0s" desc:"Wait between the shutdown request and stopping services"`
}

// Setup builds the JSON logger, makes it the default, and applies the
// config-driven options to an App that app.Main created before the config
// was loaded.
func Setup(a *app.App, lc Lifecycle) *slog.Logger {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lc.LogLevel}))
	slog.SetDefault(logger)
	for _, opt := range []app.Option{
		app.WithLogger(logger),
		app.WithStartTimeout(lc.StartTimeout),
		app.WithStopTimeout(lc.StopTimeout),
		app.WithDrainDelay(lc.DrainDelay),
	} {
		opt(a)
	}
	return logger
}
