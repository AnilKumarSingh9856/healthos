package audit_test

import (
	"testing"
	"time"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/shared/audit"
	"github.com/google/uuid"
)

func TestTimestamps(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 30, 0, 123, time.FixedZone("local", 19800))
	created := audit.NewCreated(now)
	stamps := audit.NewTimestamps(now)
	if created.CreatedAt != now.UTC() || stamps.Created != created || stamps.UpdatedAt != created.CreatedAt {
		t.Fatal("initial timestamps must share the same UTC instant")
	}
	stamps.UpdatedAt = now.UTC().Add(time.Hour)
	if stamps.CreatedAt != created.CreatedAt {
		t.Fatal("creation changed on update")
	}
}

func TestOptionalChanges(t *testing.T) {
	var record struct {
		audit.Actors
		Deleted       *audit.Change
		StatusChanged *audit.Change
	}
	if record.CreatedBy != nil || record.UpdatedBy != nil || record.Deleted != nil || record.StatusChanged != nil {
		t.Fatal("unexpected initial attribution")
	}
	now := time.Date(2026, 12, 20, 10, 30, 0, 0, time.FixedZone("local", 19800))
	actor := uuid.New()
	original := actor
	changed := audit.NewChange(now, &actor)
	record.StatusChanged = &changed
	actor = uuid.New()
	if record.StatusChanged.By == nil || *record.StatusChanged.By != original || record.StatusChanged.At != now.UTC() || record.Deleted != nil {
		t.Fatal("status change must retain its own actor and time")
	}
	deleted := audit.NewChange(now.Add(time.Hour), nil)
	record.Deleted = &deleted
	if record.Deleted.By != nil || record.Deleted.At != now.UTC().Add(time.Hour) || *record.StatusChanged.By != original {
		t.Fatal("system deletion changed status attribution")
	}
}
