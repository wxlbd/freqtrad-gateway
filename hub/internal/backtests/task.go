package backtests

import (
	"time"

	"github.com/google/uuid"
)

type Task struct {
	ID             uuid.UUID
	Type           string
	Payload        []byte
	Status         string
	LeaseID        *uuid.UUID
	LeaseOwner     *string
	LeaseExpiresAt *time.Time
	Attempt        int
}
