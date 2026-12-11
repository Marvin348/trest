package security

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHashPassword(t *testing.T) {
	password := "TestPassword123!"

	passwordHash, err := HashPassword(password)
	require.NoError(t, err)
	require.NotEmpty(t, passwordHash)
	require.NotEqual(t, password, passwordHash)
}

func TestHashPassword_UniqueSalt(t *testing.T) {
	password := "TestPassword123!"

	hash1, err := HashPassword(password)
	require.NoError(t, err)

	hash2, err := HashPassword(password)
	require.NoError(t, err)

	require.NotEqual(t, hash1, hash2)
}
