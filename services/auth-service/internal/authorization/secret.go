package authorization

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

func generateClientSecret() (string, error) {
	secret := make([]byte, 32)

	if _, err := rand.Read(secret); err != nil {
		return "", fmt.Errorf("generate client secret: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(secret), nil
}
