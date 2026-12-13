package events

import (
	"encoding/json"
	"testing"
)

func TestEvent(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(body)
	if err != nil || got.ID != e.ID {
		t.Fatal("round trip failed")
	}
	for _, invalid := range [][]byte{nil, []byte("{}"), append(append([]byte{}, body...), []byte("{}")...)} {
		if _, err := Decode(invalid); err == nil {
			t.Fatal("invalid event accepted")
		}
	}
}
