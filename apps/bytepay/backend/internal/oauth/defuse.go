package oauth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

const (
	defuseVersion    = "\xDE\xF5\x02\x00"
	defuseSaltSize   = 32
	defuseBlockSize  = 16
	defuseMACSize    = 32
	defuseMinimum    = 84
	defuseIterations = 100000
	defuseEncInfo    = "DefusePHP|V2|KeyForEncryption"
	defuseAuthInfo   = "DefusePHP|V2|KeyForAuthentication"
)

var ErrDefuseIntegrity = errors.New("defuse: integrity check failed")

func defuseKeys(password, salt []byte) (ekey, akey []byte, err error) {
	prehash := sha256.Sum256(password)
	prekey, err := pbkdf2.Key(sha256.New, string(prehash[:]), salt, defuseIterations, 32)
	if err != nil {
		return nil, nil, err
	}
	akey, err = hkdf.Key(sha256.New, prekey, salt, defuseAuthInfo, 32)
	if err != nil {
		return nil, nil, err
	}
	ekey, err = hkdf.Key(sha256.New, prekey, salt, defuseEncInfo, 32)
	return ekey, akey, err
}

func ctr(key, iv, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(data))
	cipher.NewCTR(block, iv).XORKeyStream(out, data)
	return out, nil
}

func DefuseEncryptWithPassword(plaintext, password []byte) (string, error) {
	salt := make([]byte, defuseSaltSize)
	iv := make([]byte, defuseBlockSize)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	return defuseEncrypt(plaintext, password, salt, iv)
}

func defuseEncrypt(plaintext, password, salt, iv []byte) (string, error) {
	ekey, akey, err := defuseKeys(password, salt)
	if err != nil {
		return "", err
	}
	encrypted, err := ctr(ekey, iv, plaintext)
	if err != nil {
		return "", err
	}
	message := append(append(append([]byte(defuseVersion), salt...), iv...), encrypted...)
	mac := hmac.New(sha256.New, akey)
	mac.Write(message)
	return hex.EncodeToString(mac.Sum(message)), nil
}

func DefuseDecryptWithPassword(ciphertext string, password []byte) ([]byte, error) {
	raw, err := hex.DecodeString(ciphertext)
	if err != nil {
		return nil, ErrDefuseIntegrity
	}
	if len(raw) < defuseMinimum || string(raw[:4]) != defuseVersion {
		return nil, ErrDefuseIntegrity
	}
	salt := raw[4 : 4+defuseSaltSize]
	iv := raw[4+defuseSaltSize : 4+defuseSaltSize+defuseBlockSize]
	body := raw[:len(raw)-defuseMACSize]
	tag := raw[len(raw)-defuseMACSize:]
	encrypted := raw[4+defuseSaltSize+defuseBlockSize : len(raw)-defuseMACSize]
	ekey, akey, err := defuseKeys(password, salt)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, akey)
	mac.Write(body)
	if !hmac.Equal(mac.Sum(nil), tag) {
		return nil, ErrDefuseIntegrity
	}
	return ctr(ekey, iv, encrypted)
}
