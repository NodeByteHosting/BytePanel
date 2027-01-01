package laravel

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidPayload = errors.New("laravel: the payload is invalid")

var ErrInvalidMAC = errors.New("laravel: the MAC is invalid")

type Encrypter struct {
	key []byte
}

type payload struct {
	IV    string `json:"iv"`
	Value string `json:"value"`
	MAC   string `json:"mac"`
	Tag   string `json:"tag"`
}

func ParseKey(appKey string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(appKey, "base64:"); ok {
		key, err := base64.StdEncoding.DecodeString(rest)
		if err != nil {
			return nil, fmt.Errorf("laravel: APP_KEY is not valid base64: %w", err)
		}
		return key, nil
	}
	return []byte(appKey), nil
}

func NewEncrypter(appKey string) (*Encrypter, error) {
	key, err := ParseKey(appKey)
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("laravel: APP_KEY must be 32 bytes for AES-256-CBC, got %d", len(key))
	}
	return &Encrypter{key: key}, nil
}

func (e *Encrypter) EncryptString(plain string) (string, error) {
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}

	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	padded := pad([]byte(plain), aes.BlockSize)
	sealed := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(sealed, padded)

	p := payload{
		IV:    base64.StdEncoding.EncodeToString(iv),
		Value: base64.StdEncoding.EncodeToString(sealed),
	}
	p.MAC = e.mac(p.IV, p.Value)

	encoded, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(encoded), nil
}

func (e *Encrypter) DecryptString(encrypted string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", ErrInvalidPayload
	}

	var p payload
	if err := json.Unmarshal(raw, &p); err != nil || p.IV == "" || p.Value == "" {
		return "", ErrInvalidPayload
	}

	expected, err := hex.DecodeString(e.mac(p.IV, p.Value))
	if err != nil {
		return "", ErrInvalidMAC
	}
	given, err := hex.DecodeString(p.MAC)
	if err != nil || !hmac.Equal(expected, given) {
		return "", ErrInvalidMAC
	}

	iv, err := base64.StdEncoding.DecodeString(p.IV)
	if err != nil || len(iv) != aes.BlockSize {
		return "", ErrInvalidPayload
	}
	sealed, err := base64.StdEncoding.DecodeString(p.Value)
	if err != nil || len(sealed) == 0 || len(sealed)%aes.BlockSize != 0 {
		return "", ErrInvalidPayload
	}

	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	plain := make([]byte, len(sealed))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, sealed)

	unpadded, err := unpad(plain, aes.BlockSize)
	if err != nil {
		return "", err
	}
	return string(unpadded), nil
}

func (e *Encrypter) mac(iv, value string) string {
	h := hmac.New(sha256.New, e.key)
	h.Write([]byte(iv + value))
	return hex.EncodeToString(h.Sum(nil))
}

func pad(data []byte, size int) []byte {
	n := size - len(data)%size
	return append(data, bytes.Repeat([]byte{byte(n)}, n)...)
}

func unpad(data []byte, size int) ([]byte, error) {
	if len(data) == 0 || len(data)%size != 0 {
		return nil, ErrInvalidPayload
	}
	n := int(data[len(data)-1])
	if n == 0 || n > size || n > len(data) {
		return nil, ErrInvalidPayload
	}
	for _, b := range data[len(data)-n:] {
		if int(b) != n {
			return nil, ErrInvalidPayload
		}
	}
	return data[:len(data)-n], nil
}
