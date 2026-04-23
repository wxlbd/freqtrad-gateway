package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

const keySizeBytes = 32

var ErrInvalidKeySize = errors.New("crypto: key must be 32 bytes")

type AEAD struct {
	cipher    cipher.AEAD
	nonceSize int
}

func NewAEAD(key []byte) (*AEAD, error) {
	if len(key) != keySizeBytes {
		return nil, ErrInvalidKeySize
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("new cipher: %w", err)
	}

	aeadCipher, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("new gcm: %w", err)
	}

	return &AEAD{
		cipher:    aeadCipher,
		nonceSize: aeadCipher.NonceSize(),
	}, nil
}

func (a *AEAD) Encrypt(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, a.nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("read nonce: %w", err)
	}

	return a.cipher.Seal(nonce, nonce, plaintext, nil), nil
}

func (a *AEAD) Decrypt(sealed []byte) ([]byte, error) {
	if len(sealed) < a.nonceSize {
		return nil, errors.New("crypto: sealed payload too short")
	}

	nonce := sealed[:a.nonceSize]
	ciphertext := sealed[a.nonceSize:]

	plaintext, err := a.cipher.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}
	return plaintext, nil
}
