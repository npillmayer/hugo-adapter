package contract

import (
	"encoding/json"
	"testing"
	"time"
)

func TestStrictScalarWireTypes(t *testing.T) {
	type event struct {
		At time.Time `json:"at"`
	}
	want := event{time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got event
	if err := DecodeStrict(b, &got); err != nil || !got.At.Equal(want.At) {
		t.Fatal("timestamp roundtrip", err)
	}
	for _, bad := range []string{`{"at":null}`, `{"at":"invalid"}`, `{"At":"2026-12-09T12:00:00Z"}`, `{"at":"2026-12-09T12:00:00Z","at":"2026-12-10T12:00:00Z"}`, `{"at":{}}`} {
		if DecodeStrict([]byte(bad), &got) == nil {
			t.Fatal("accepted invalid scalar contract", bad)
		}
	}
}
