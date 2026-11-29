package platform

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Broker is the NATS settings shared by the relay and the consumer.
type Broker struct {
	Brokers     []string `conf:"required" desc:"NATS server addresses (host:port), comma separated"`
	BrokerToken string   `conf:"required,secret" desc:"NATS auth token"`
	Stream      string   `default:"LEDGER" desc:"JetStream stream holding ledger events"`
	Subject     string   `default:"ledger.card" desc:"Subject prefix; events go to <subject>.<card id>"`
}

// Connect opens a NATS connection that reconnects forever and does not
// buffer publishes while disconnected (a publish then fails fast). It does
// not block when the server is down.
func Connect(b Broker, name string, logger *slog.Logger) (*nats.Conn, error) {
	urls := make([]string, len(b.Brokers))
	for i, h := range b.Brokers {
		if !strings.Contains(h, "://") {
			h = "nats://" + h
		}
		urls[i] = h
	}
	nc, err := nats.Connect(strings.Join(urls, ","),
		nats.Name(name),
		nats.Token(b.BrokerToken),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(250*time.Millisecond),
		nats.ReconnectBufSize(-1),
		nats.RetryOnFailedConnect(true),
		nats.IgnoreDiscoveredServers(),
		nats.Timeout(2*time.Second),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			logger.Warn("broker disconnected", "err", err)
		}),
		nats.ReconnectHandler(func(*nats.Conn) { logger.Info("broker reconnected") }),
		nats.ErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) {
			logger.Warn("broker error", "err", err)
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("nats connect: %w", err)
	}
	return nc, nil
}

// StreamConfig is the stream both sides agree on.
func StreamConfig(b Broker) jetstream.StreamConfig {
	return jetstream.StreamConfig{
		Name:      b.Stream,
		Subjects:  []string{b.Subject + ".>"},
		Storage:   jetstream.FileStorage,
		Retention: jetstream.LimitsPolicy,
		MaxAge:    48 * time.Hour,
	}
}
