package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

// ErrOpen 密文无法还原（密钥不符或数据被篡改）。
var ErrOpen = errors.New("secret: 无法解密")

// aead 以 purpose + secret 经 SHA-256 派生 AES-256 密钥；purpose 隔离不同用途，避免同一密钥跨用途复用。
func aead(purpose, secret string) (cipher.AEAD, error) {
	key := sha256.Sum256([]byte(purpose + "\x00" + secret))
	blk, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

// Seal 用 AES-256-GCM 加密，输出 base64(nonce || ciphertext)。
func Seal(purpose, secret, plaintext string) (string, error) {
	g, err := aead(purpose, secret)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(g.Seal(nonce, nonce, []byte(plaintext), nil)), nil
}

// Open 解密 Seal 的输出；密钥不符、purpose 不符或被篡改时返回 ErrOpen。
func Open(purpose, secret, sealed string) (string, error) {
	g, err := aead(purpose, secret)
	if err != nil {
		return "", err
	}
	raw, err := base64.RawStdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < g.NonceSize() {
		return "", ErrOpen
	}
	out, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], nil)
	if err != nil {
		return "", ErrOpen
	}
	return string(out), nil
}
