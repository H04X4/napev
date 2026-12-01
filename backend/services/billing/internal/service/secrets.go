package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// sealer encrypts secrets kept in the database (the YooMoney token and notification
// secret) with AES-256-GCM, so a database dump alone doesn't expose them.
type sealer struct {
	aead cipher.AEAD
}

const sealedPrefix = "sealed:v1:"

var errUnseal = errors.New("stored secret can't be decrypted with the current BILLING_SECRET_KEY")

func newSealer(key string) *sealer {
	if key == "" {
		return &sealer{}
	}
	sum := sha256.Sum256([]byte("napev/billing/secrets/v1\x00" + key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		panic(err) // a 32-byte key is always valid
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return &sealer{aead: aead}
}

func (s *sealer) seal(plain string) string {
	if plain == "" || s.aead == nil {
		return plain
	}
	nonce := make([]byte, s.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return sealedPrefix + base64.RawStdEncoding.EncodeToString(s.aead.Seal(nonce, nonce, []byte(plain), nil))
}

// open decrypts a sealed value; values stored before sealing existed pass through.
func (s *sealer) open(stored string) (string, error) {
	if !strings.HasPrefix(stored, sealedPrefix) {
		return stored, nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(stored[len(sealedPrefix):])
	if s.aead == nil || err != nil || len(raw) < s.aead.NonceSize() {
		return "", errUnseal
	}
	n := s.aead.NonceSize()
	plain, err := s.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", errUnseal
	}
	return string(plain), nil
}
