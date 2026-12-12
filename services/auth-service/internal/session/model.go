package session

import (
	"time"
	"uuid"
)

type Session struct {
	UserID    uuid.UUID
	CreatedAt time.Time
	ExpiresAt time.Time
}

type CreatedSession struct {
    ID        string
    ExpiresAt time.Time
}