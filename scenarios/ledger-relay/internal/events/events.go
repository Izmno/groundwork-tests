// Package events is the wire format between the relay and the consumer.
package events

import "encoding/json"

// Stream and subjects on JetStream.
const (
	Stream        = "LEDGER"
	SubjectPrefix = "ledger.events."
	Subjects      = SubjectPrefix + ">"
)

// Event types.
const (
	Charged  = "card.charged"
	Refunded = "card.refunded"
)

// Envelope is what the relay publishes for one outbox row.
type Envelope struct {
	OutboxID int64           `json:"outbox_id"`
	EventID  string          `json:"event_id"`
	Type     string          `json:"type"`
	CardID   string          `json:"card_id"`
	Payload  json.RawMessage `json:"payload"`
}

// Payload is the body of both event types, as written to the outbox.
type Payload struct {
	OperationID int64  `json:"operation_id"`
	MerchantID  string `json:"merchant_id"`
	Amount      int64  `json:"amount"`
	ChargeID    int64  `json:"charge_id,omitempty"`
	Day         string `json:"day"` // YYYY-MM-DD, UTC, of the operation
}
