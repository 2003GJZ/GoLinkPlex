package signaling

import (
	"bytes"
	"compress/zlib"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

const sealedEnvelopeVersion byte = 1

var (
	ErrInvalidEnvelopeWindow = errors.New("signal envelope expires_at must be later than issued_at")
	ErrEnvelopeTooLarge      = errors.New("sealed signal envelope exceeds maximum length")
	ErrEmptySecret           = errors.New("signal secret must not be empty")
)

type Envelope struct {
	SessionID      string            `json:"session_id"`
	NodeID         string            `json:"node_id"`
	SDP            string            `json:"sdp"`
	CandidateAddrs []string          `json:"candidate_addrs,omitempty"`
	IssuedAt       time.Time         `json:"issued_at"`
	ExpiresAt      time.Time         `json:"expires_at"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

type SealOptions struct {
	MaxEncodedBytes int
}

func Seal(env Envelope, secret []byte, opts SealOptions) (string, error) {
	if len(secret) == 0 {
		return "", ErrEmptySecret
	}
	if !env.ExpiresAt.After(env.IssuedAt) {
		return "", ErrInvalidEnvelopeWindow
	}

	raw, err := json.Marshal(env)
	if err != nil {
		return "", fmt.Errorf("marshal envelope: %w", err)
	}

	compressed, err := compress(raw)
	if err != nil {
		return "", fmt.Errorf("compress envelope: %w", err)
	}

	encrypted, err := encrypt(compressed, secret)
	if err != nil {
		return "", fmt.Errorf("encrypt envelope: %w", err)
	}

	encoded := base64.RawURLEncoding.EncodeToString(encrypted)
	if opts.MaxEncodedBytes > 0 && len(encoded) > opts.MaxEncodedBytes {
		return "", ErrEnvelopeTooLarge
	}
	return encoded, nil
}

func Open(encoded string, secret []byte) (Envelope, error) {
	var env Envelope
	if len(secret) == 0 {
		return env, ErrEmptySecret
	}

	encrypted, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return env, fmt.Errorf("decode envelope: %w", err)
	}

	compressed, err := decrypt(encrypted, secret)
	if err != nil {
		return env, fmt.Errorf("decrypt envelope: %w", err)
	}

	raw, err := decompress(compressed)
	if err != nil {
		return env, fmt.Errorf("decompress envelope: %w", err)
	}

	if err := json.Unmarshal(raw, &env); err != nil {
		return env, fmt.Errorf("unmarshal envelope: %w", err)
	}
	if !env.ExpiresAt.After(env.IssuedAt) {
		return env, ErrInvalidEnvelopeWindow
	}
	return env, nil
}

func compress(input []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(input); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decompress(input []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(input))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

func encrypt(plaintext, secret []byte) ([]byte, error) {
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}

	ciphertext := aead.Seal(nil, nonce, plaintext, []byte{sealedEnvelopeVersion})
	payload := make([]byte, 1+len(nonce)+len(ciphertext))
	payload[0] = sealedEnvelopeVersion
	copy(payload[1:1+len(nonce)], nonce)
	copy(payload[1+len(nonce):], ciphertext)
	return payload, nil
}

func decrypt(payload, secret []byte) ([]byte, error) {
	key := sha256.Sum256(secret)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(payload) < 1+aead.NonceSize() {
		return nil, errors.New("sealed envelope payload too short")
	}
	if payload[0] != sealedEnvelopeVersion {
		return nil, fmt.Errorf("unsupported envelope version: %d", payload[0])
	}

	nonce := payload[1 : 1+aead.NonceSize()]
	ciphertext := payload[1+aead.NonceSize():]
	return aead.Open(nil, nonce, ciphertext, []byte{payload[0]})
}
