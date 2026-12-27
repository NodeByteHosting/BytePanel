package oauth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type Keys struct {
	storage string
	mu      sync.Mutex
	private *rsa.PrivateKey
	public  *rsa.PublicKey
}

func NewKeys(storagePath string) *Keys {
	return &Keys{storage: storagePath}
}

func (k *Keys) path(kind string) string {
	return filepath.Join(k.storage, "oauth-"+kind+".key")
}

func (k *Keys) contents(kind string) ([]byte, error) {
	env := "PASSPORT_PRIVATE_KEY"
	if kind == "public" {
		env = "PASSPORT_PUBLIC_KEY"
	}
	if v := strings.ReplaceAll(os.Getenv(env), `\n`, "\n"); v != "" {
		return []byte(v), nil
	}
	return os.ReadFile(k.path(kind))
}

var ErrNoKey = errors.New("oauth: key not available")

func (k *Keys) Private() (*rsa.PrivateKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.private != nil {
		return k.private, nil
	}
	raw, err := k.contents("private")
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, ErrNoKey
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rsaKey, ok := key.(*rsa.PrivateKey); ok {
			k.private = rsaKey
			return rsaKey, nil
		}
		return nil, ErrNoKey
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	k.private = key
	return key, nil
}

func (k *Keys) Public() (*rsa.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.public != nil {
		return k.public, nil
	}
	raw, err := k.contents("public")
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, ErrNoKey
	}
	if key, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		if rsaKey, ok := key.(*rsa.PublicKey); ok {
			k.public = rsaKey
			return rsaKey, nil
		}
		return nil, ErrNoKey
	}
	key, err := x509.ParsePKCS1PublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	k.public = key
	return key, nil
}

func (k *Keys) Ensure() error {
	public, private := k.path("public"), k.path("private")
	if exists(public) || exists(private) {
		return nil
	}
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return err
	}
	publicMode, privateMode := os.FileMode(0o660), os.FileMode(0o600)
	if runtime.GOOS == "windows" {
		publicMode, privateMode = 0o666, 0o666
	}
	if err := os.WriteFile(public, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub}), publicMode); err != nil {
		return err
	}
	return os.WriteFile(private, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), privateMode)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
