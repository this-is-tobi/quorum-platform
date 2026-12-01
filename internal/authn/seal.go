package authn

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

// keySize is the session key's length: AES-256's.
const keySize = 32

// errSealed is every failure to open sealed bytes, whatever the cause: another key,
// another session's bytes, or bytes changed since they were sealed look alike.
var errSealed = errors.New("authn: the sealed bytes do not open under this key for this session")

// Seal encrypts plaintext with AES-256-GCM under key, bound to associated: the result
// opens only under the same key with the same associated data, so tokens sealed for
// one session, the hash of its id given as associated, never open as another's. A
// fresh random nonce leads the result.
func Seal(key, plaintext, associated []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(plaintext)+aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plaintext, associated), nil
}

// Open is Seal's inverse. Bytes that do not open, for any reason, are errSealed.
func Open(key, sealed, associated []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize()+aead.Overhead() {
		return nil, errSealed
	}
	plaintext, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], associated)
	if err != nil {
		return nil, errSealed
	}
	return plaintext, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != keySize {
		return nil, errors.New("authn: the session key is not 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// keyID names a key without telling it: the first 8 hex digits of its SHA-256. A
// session keeps the id of the key its tokens were sealed under, so a session of
// another key is known as one before anything is opened.
func keyID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:])[:8]
}
