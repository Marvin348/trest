package secretcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
)

// Encrypt writes version 2 values using AES-GCM with an automatically generated nonce.
// Rotate keys before 2^32 encryptions across all instances sharing the same key.
func Encrypt(plaintext string, key []byte, keyID string,
	associatedData []byte,
) (EncryptedValue, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return EncryptedValue{}, fmt.Errorf("create AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return EncryptedValue{}, fmt.Errorf("create GCM: %w", err)
	}

	ciphertext := gcm.Seal(nil, nil, []byte(plaintext), associatedData)

	return EncryptedValue{
		Version:    2,
		KeyID:      keyID,
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}, nil
}

// Decrypt reads version 1 and version 2 values with the original associated data.
func Decrypt(value EncryptedValue, key []byte, associatedData []byte) (string, error) {
	if value.Version != 1 && value.Version != 2 {
		return "", fmt.Errorf("unsupported encryption version: %d", value.Version)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return "", fmt.Errorf("create GCM: %w", err)
	}

	ciphertext, err := base64.StdEncoding.DecodeString(value.Ciphertext)
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}

	if value.Version == 1 {
		nonce, err := base64.StdEncoding.DecodeString(value.Nonce)
		if err != nil {
			return "", fmt.Errorf("decode nonce: %w", err)
		}
		// Version 1 stores the standard 96-bit GCM nonce separately.
		if len(nonce) != 12 {
			return "", fmt.Errorf("invalid nonce size")
		}
		ciphertext = append(nonce, ciphertext...)
	}

	plaintext, err := gcm.Open(nil, nil, ciphertext, associatedData)
	if err != nil {
		return "", fmt.Errorf("decrypt value: %w", err)
	}

	return string(plaintext), nil
}
