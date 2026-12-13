package logging

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestNewEmitsJSONWithServiceAndLevel(t *testing.T) {
	var output bytes.Buffer
	logger, err := New(&output, "debug", "api")
	if err != nil {
		t.Fatal(err)
	}
	logger.Debug().Msg("started")
	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["service"] != "api" || entry["level"] != "debug" || entry["message"] != "started" {
		t.Fatalf("unexpected log entry: %v", entry)
	}
}

func TestNewRejectsInvalidConfiguration(t *testing.T) {
	if _, err := New(&bytes.Buffer{}, "verbose", "api"); err == nil {
		t.Fatal("invalid log level accepted")
	}
	if _, err := New(&bytes.Buffer{}, "info", ""); err == nil {
		t.Fatal("empty service name accepted")
	}
}
