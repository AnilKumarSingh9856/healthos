// Package events defines the synthetic delivery probe, not a product event contract.
package events

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"
)

const Topic = "healthos.dev.delivery.v1"

var uuidPattern = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

type Event struct {
	ID         string    `json:"event_id"`
	Type       string    `json:"type"`
	Version    int       `json:"schema_version"`
	OccurredAt time.Time `json:"occurred_at"`
}

func ID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func New() (Event, error) {
	id, err := ID()
	return Event{ID: id, Type: "foundation.delivery.v1", Version: 1, OccurredAt: time.Now().UTC()}, err
}

func Decode(body []byte) (Event, error) {
	var event Event
	if len(body) == 0 || len(body) > 8192 {
		return event, errors.New("invalid event size")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&event); err != nil {
		return event, errors.New("invalid event encoding")
	}
	if dec.Decode(new(any)) != io.EOF || !uuidPattern.MatchString(event.ID) || event.Type != "foundation.delivery.v1" || event.Version != 1 || event.OccurredAt.IsZero() {
		return event, errors.New("invalid event contract")
	}
	return event, nil
}
