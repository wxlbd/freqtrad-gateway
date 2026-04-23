package crypto

import (
	"bytes"
	"testing"
)

func TestAEAD_RoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)

	aead, err := NewAEAD(key)
	if err != nil {
		t.Fatalf("NewAEAD() error = %v", err)
	}

	plaintext := []byte("secret payload")
	sealed, err := aead.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}
	if bytes.Equal(sealed, plaintext) {
		t.Fatalf("Encrypt() returned plaintext unchanged")
	}

	got, err := aead.Decrypt(sealed)
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("Decrypt() = %q, want %q", got, plaintext)
	}
}

func TestAEAD_TamperFailsAuth(t *testing.T) {
	key := bytes.Repeat([]byte{2}, 32)

	aead, err := NewAEAD(key)
	if err != nil {
		t.Fatalf("NewAEAD() error = %v", err)
	}

	sealed, err := aead.Encrypt([]byte("secret payload"))
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	sealed[len(sealed)-1] ^= 0xFF

	if _, err := aead.Decrypt(sealed); err == nil {
		t.Fatal("Decrypt() error = nil, want authentication failure")
	}
}

func TestNewAEAD_RejectsWrongKeySize(t *testing.T) {
	tests := []struct {
		name string
		key  []byte
	}{
		{
			name: "short key",
			key:  bytes.Repeat([]byte{1}, 16),
		},
		{
			name: "long key",
			key:  bytes.Repeat([]byte{1}, 64),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewAEAD(tt.key); err == nil {
				t.Fatal("NewAEAD() error = nil, want key size error")
			}
		})
	}
}
