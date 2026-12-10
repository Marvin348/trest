package user

import (
	"time"
	"uuid"
)

type User struct {
	ID        uuid.UUID
	Email     string
	CreatedAt time.Time
}

type UserCredentials struct {
	UserID       uuid.UUID
	PasswordHash string
	UpdatedAt    time.Time
}

type UserIdentity struct {
	UserID         uuid.UUID
	Provider       string
	ProviderUserID string
	CreatedAt      time.Time
}
