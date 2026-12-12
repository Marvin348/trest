package user

import (
	"time"
	"uuid"
)

type RegisterInput struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

type RegisterParams struct {
	Email    string
	Password string
}

type RegisterResponse struct {
	ID        uuid.UUID
	Email     string
	CreatedAt time.Time
}

type LoginInput struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,max=128"`
}

type LoginParams struct {
	Email    string
	Password string
}
