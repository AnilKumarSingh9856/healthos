// Package audit provides metadata for domain models. The owning domain decides
// which changes are allowed and the application supplies the time and actor.
package audit

import (
	"time"

	"github.com/google/uuid"
)

// Created can be embedded alone in append-only records.
type Created struct {
	CreatedAt time.Time
}

func NewCreated(at time.Time) Created {
	return Created{CreatedAt: at.UTC()}
}

// Timestamps records the same instant for creation and the initial write.
type Timestamps struct {
	Created
	UpdatedAt time.Time
}

func NewTimestamps(at time.Time) Timestamps {
	created := NewCreated(at)
	return Timestamps{Created: created, UpdatedAt: created.CreatedAt}
}

// Actors is optional even on models with timestamps. Nil means no user was
// attributed, for example during a system operation.
type Actors struct {
	CreatedBy *uuid.UUID
	UpdatedBy *uuid.UUID
}

// Change records a single action. Use separate named *Change fields for
// independent actions such as deletion and status changes. Nil means the
// action has not occurred. The domain owns the associated status or policy.
type Change struct {
	At time.Time
	By *uuid.UUID
}

// NewChange snapshots the actor ID so a caller cannot alter it later.
func NewChange(at time.Time, actor *uuid.UUID) Change {
	change := Change{At: at.UTC()}
	if actor != nil {
		id := *actor
		change.By = &id
	}
	return change
}
