package secretcrypto

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
)

const testKey = "0123456789abcdef0123456789abcdef"
const testAssociatedData = "test-context"
const legacyTestAssociatedData = "36:11111111-1111-4111-8111-1111111111115:TOKEN"

func TestEncryptDecrypt(t *testing.T) {
	for _, tc := range []struct {
		name           string
		plaintext      string
		associatedData []byte
	}{
		{"empty", "", []byte(testAssociatedData)},
		{"regular", "my-secret-password", []byte(testAssociatedData)},
		{"unicode", "Passwort-äöü-🔐", []byte(testAssociatedData)},
		{"multiline", "line one\nline two", []byte(testAssociatedData)},
		{"without associated data", "secret", nil},
		{"binary associated data", "secret", []byte{0, 1, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encrypted, err := Encrypt(tc.plaintext, []byte(testKey), "test-key", tc.associatedData)
			if err != nil {
				t.Fatal(err)
			}
			if encrypted.Version != 2 || encrypted.KeyID != "test-key" || encrypted.Nonce != "" {
				t.Fatal("expected version 2 with the requested key ID and an embedded nonce")
			}

			data, err := json.Marshal(encrypted)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"nonce"`)) {
				t.Fatal("version 2 must omit the separate nonce field")
			}
			var stored EncryptedValue
			if err := json.Unmarshal(data, &stored); err != nil {
				t.Fatal(err)
			}
			plaintext, err := Decrypt(stored, []byte(testKey), tc.associatedData)
			if err != nil {
				t.Fatal(err)
			}
			if plaintext != tc.plaintext {
				t.Fatalf("expected %q, got %q", tc.plaintext, plaintext)
			}
		})
	}
}

func TestDecryptRejectsWrongAssociatedData(t *testing.T) {
	encrypted := encryptTestValue(t)
	for _, associatedData := range [][]byte{nil, []byte("other-context")} {
		plaintext, err := Decrypt(encrypted, []byte(testKey), associatedData)
		if err == nil || plaintext != "" {
			t.Fatal("expected decryption with different associated data to fail")
		}
	}
}

func TestDecryptRejectsTamperedValue(t *testing.T) {
	encrypted := encryptTestValue(t)
	original := decodeTestCiphertext(t, encrypted)
	for _, tc := range []struct {
		name   string
		offset int
	}{
		{"nonce", 0},
		{"ciphertext", 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ciphertext := bytes.Clone(original)
			ciphertext[tc.offset] ^= 1
			value := encrypted
			value.Ciphertext = base64.StdEncoding.EncodeToString(ciphertext)
			plaintext, err := Decrypt(value, []byte(testKey), []byte(testAssociatedData))
			if err == nil || plaintext != "" {
				t.Fatal("expected authenticated decryption to reject modified data")
			}
		})
	}
}

func TestDecryptRejectsWrongKey(t *testing.T) {
	encrypted := encryptTestValue(t)
	plaintext, err := Decrypt(encrypted, bytes.Repeat([]byte{1}, 32), []byte(testAssociatedData))
	if err == nil || plaintext != "" {
		t.Fatal("expected decryption with a different key to fail")
	}
}

func TestAESKeyLengths(t *testing.T) {
	for _, length := range []int{16, 24, 32} {
		t.Run(fmt.Sprintf("valid/%d", length), func(t *testing.T) {
			key := bytes.Repeat([]byte{1}, length)
			encrypted, err := Encrypt("secret", key, "test-key", nil)
			if err != nil {
				t.Fatal(err)
			}
			plaintext, err := Decrypt(encrypted, key, nil)
			if err != nil || plaintext != "secret" {
				t.Fatalf("decryption failed: plaintext=%q, err=%v", plaintext, err)
			}
		})
	}

	encrypted := encryptTestValue(t)
	for _, length := range []int{0, 15, 17, 23, 25, 31, 33} {
		t.Run(fmt.Sprintf("invalid/%d", length), func(t *testing.T) {
			key := make([]byte, length)
			if _, err := Encrypt("secret", key, "test-key", nil); err == nil {
				t.Fatal("expected encryption to reject the key length")
			}
			if _, err := Decrypt(encrypted, key, []byte(testAssociatedData)); err == nil {
				t.Fatal("expected decryption to reject the key length")
			}
		})
	}
}

func TestEncryptUsesRandomNonce(t *testing.T) {
	first := encryptTestValue(t)
	second := encryptTestValue(t)
	firstBytes := decodeTestCiphertext(t, first)
	secondBytes := decodeTestCiphertext(t, second)
	if bytes.Equal(firstBytes[:12], secondBytes[:12]) {
		t.Fatal("expected different nonces for consecutive encryptions")
	}
	if first.Ciphertext == second.Ciphertext {
		t.Fatal("expected different ciphertexts for consecutive encryptions")
	}
}

func TestDecryptLegacyValue(t *testing.T) {
	associatedData := []byte(legacyTestAssociatedData)
	plaintext, err := Decrypt(legacyTestValue(), []byte(testKey), associatedData)
	if err != nil {
		t.Fatal(err)
	}
	if plaintext != "secret" {
		t.Fatalf("expected legacy plaintext %q, got %q", "secret", plaintext)
	}
	if _, err := Decrypt(legacyTestValue(), []byte(testKey), []byte("wrong-context")); err == nil {
		t.Fatal("expected legacy decryption to require its original associated data")
	}
}

func TestDecryptRejectsMalformedValues(t *testing.T) {
	legacy := legacyTestValue()
	encrypted, err := Encrypt("secret", []byte(testKey), "test-key", []byte(legacyTestAssociatedData))
	if err != nil {
		t.Fatal(err)
	}
	ciphertext := decodeTestCiphertext(t, encrypted)
	truncated := base64.StdEncoding.EncodeToString(ciphertext[:len(ciphertext)-1])
	for _, tc := range []struct {
		name  string
		value EncryptedValue
	}{
		{"unsupported version", EncryptedValue{Version: 999}},
		{"invalid ciphertext base64", EncryptedValue{Version: 2, Ciphertext: "%%%"}},
		{"empty ciphertext", EncryptedValue{Version: 2}},
		{"short ciphertext", EncryptedValue{Version: 2, Ciphertext: "c2hvcnQ="}},
		{"truncated ciphertext", EncryptedValue{Version: 2, Ciphertext: truncated}},
		{"invalid legacy nonce base64", EncryptedValue{Version: 1, Nonce: "%%%", Ciphertext: legacy.Ciphertext}},
		{"missing legacy nonce", EncryptedValue{Version: 1, Ciphertext: legacy.Ciphertext}},
		{"wrong legacy nonce length", EncryptedValue{Version: 1, Nonce: "c2hvcnQ=", Ciphertext: legacy.Ciphertext}},
		{"invalid legacy ciphertext base64", EncryptedValue{Version: 1, Nonce: legacy.Nonce, Ciphertext: "%%%"}},
		{"empty legacy ciphertext", EncryptedValue{Version: 1, Nonce: legacy.Nonce}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plaintext, err := Decrypt(tc.value, []byte(testKey), []byte(legacyTestAssociatedData))
			if err == nil || plaintext != "" {
				t.Fatal("expected malformed encrypted value to be rejected")
			}
		})
	}
}

func encryptTestValue(t *testing.T) EncryptedValue {
	t.Helper()
	encrypted, err := Encrypt("secret", []byte(testKey), "test-key", []byte(testAssociatedData))
	if err != nil {
		t.Fatal(err)
	}
	return encrypted
}

func decodeTestCiphertext(t *testing.T, value EncryptedValue) []byte {
	t.Helper()
	ciphertext, err := base64.StdEncoding.DecodeString(value.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	return ciphertext
}

// Captured from the original version 1 implementation before the format change.
func legacyTestValue() EncryptedValue {
	return EncryptedValue{
		Version:    1,
		KeyID:      "test-key",
		Nonce:      "eTGc0ZyqaTXmxh2c",
		Ciphertext: "c1sDbN+VkL6KyL9BSEPsiSqJoc8dCQ==",
	}
}
