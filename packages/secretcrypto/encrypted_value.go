package secretcrypto

type EncryptedValue struct {
	Version    int    `json:"version"`
	KeyID      string `json:"key_id"`
	Nonce      string `json:"nonce,omitempty"` // Used only by version 1 values.
	Ciphertext string `json:"ciphertext"`
}
