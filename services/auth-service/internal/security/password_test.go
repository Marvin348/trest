package security

import (
	"testing"

	"github.com/stretchr/testify/assert"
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

func TestVerifyPassword(t *testing.T) {
	password := "TestPassword123!"

	passwordHash, err := HashPassword(password)
	require.NoError(t, err)
	require.NotEqual(t, password, passwordHash)

	verifyPassword, err := VerifyPassword(password, passwordHash)
	require.NoError(t, err)
	require.NotEqual(t, password, verifyPassword)
}

func TestVerifyWrongPassword(t *testing.T) {
	password := "TestPassword123!"

	passwordHash, err := HashPassword(password)
	require.NoError(t, err)
	require.NotEqual(t, password, passwordHash)

	verifyPassword, err := VerifyPassword("123456789", passwordHash)
	assert.NoError(t, err)
	assert.False(t, verifyPassword)
}

func TestVerifyPassword_InvalidPHC(t *testing.T) {
	// Valid base64 strings for 16-byte salt and 32-byte hash
	validSalt := "AAAAAAAAAAAAAAAAAAAAAA"                      // 16 zero bytes
	validHash := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" // 32 zero bytes

	tests := []struct {
		name        string
		encodedHash string
		wantErr     string
	}{
		{
			name:        "empty string",
			encodedHash: "",
			wantErr:     "invalid hash format",
		},
		{
			name:        "wrong number of segments",
			encodedHash: "$argon2id$v=19$m=65536,t=3,p=2$onlyfivesegments",
			wantErr:     "invalid hash format",
		},
		{
			name:        "unsupported algorithm",
			encodedHash: "$argon2i$v=19$m=65536,t=3,p=2$" + validSalt + "$" + validHash,
			wantErr:     "unsupported algorithm: argon2i",
		},
		{
			name:        "unparseable version",
			encodedHash: "$argon2id$v=abc$m=65536,t=3,p=2$" + validSalt + "$" + validHash,
			wantErr:     "parse version",
		},
		{
			name:        "incompatible version",
			encodedHash: "$argon2id$v=18$m=65536,t=3,p=2$" + validSalt + "$" + validHash,
			wantErr:     "incompatible argon2 version: 18",
		},
		{
			name:        "unparseable parameters",
			encodedHash: "$argon2id$v=19$m=abc,t=3,p=2$" + validSalt + "$" + validHash,
			wantErr:     "parse parameters",
		},
		{
			name:        "memory too low",
			encodedHash: "$argon2id$v=19$m=1024,t=3,p=2$" + validSalt + "$" + validHash,
			wantErr:     "invalid memory parameter",
		},
		{
			name:        "memory too high",
			encodedHash: "$argon2id$v=19$m=200000,t=3,p=2$" + validSalt + "$" + validHash,
			wantErr:     "invalid memory parameter",
		},
		{
			name:        "iterations too low",
			encodedHash: "$argon2id$v=19$m=65536,t=0,p=2$" + validSalt + "$" + validHash,
			wantErr:     "invalid iterations parameter",
		},
		{
			name:        "iterations too high",
			encodedHash: "$argon2id$v=19$m=65536,t=6,p=2$" + validSalt + "$" + validHash,
			wantErr:     "invalid iterations parameter",
		},
		{
			name:        "parallelism too low",
			encodedHash: "$argon2id$v=19$m=65536,t=3,p=0$" + validSalt + "$" + validHash,
			wantErr:     "invalid parallelism parameter",
		},
		{
			name:        "parallelism too high",
			encodedHash: "$argon2id$v=19$m=65536,t=3,p=5$" + validSalt + "$" + validHash,
			wantErr:     "invalid parallelism parameter",
		},
		{
			name:        "invalid base64 salt",
			encodedHash: "$argon2id$v=19$m=65536,t=3,p=2$!!!invalid!!!$" + validHash,
			wantErr:     "decode salt",
		},
		{
			name:        "invalid base64 hash",
			encodedHash: "$argon2id$v=19$m=65536,t=3,p=2$" + validSalt + "$!!!invalid!!!",
			wantErr:     "decode hash",
		},
		{
			name:        "invalid salt length",
			encodedHash: "$argon2id$v=19$m=65536,t=3,p=2$c2hvcnQ$" + validHash,
			wantErr:     "invalid salt length",
		},
		{
			name:        "invalid hash length",
			encodedHash: "$argon2id$v=19$m=65536,t=3,p=2$" + validSalt + "$c2hvcnQ",
			wantErr:     "invalid hash length",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			match, err := VerifyPassword("TestPassword123!", tt.encodedHash)

			assert.ErrorContains(t, err, tt.wantErr)
			assert.False(t, match)
		})
	}
}
