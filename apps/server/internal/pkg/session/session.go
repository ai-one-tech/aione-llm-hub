// Package session 实现无状态的 HMAC-SHA256 签名会话令牌。
package session

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var ErrInvalid = errors.New("会话无效或已过期")

type payload struct {
	U string `json:"u"`
	E int64  `json:"e"` // 过期 unix 秒
}

type Signer struct {
	secret []byte
	now    func() time.Time
}

func NewSigner(secret string) *Signer {
	return &Signer{secret: []byte(secret), now: time.Now}
}

func (s *Signer) mac(data string) string {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// Issue 签发令牌。
func (s *Signer) Issue(username string, ttl time.Duration) string {
	b, _ := json.Marshal(payload{U: username, E: s.now().Add(ttl).Unix()})
	body := base64.RawURLEncoding.EncodeToString(b)
	return body + "." + s.mac(body)
}

// Verify 校验签名与过期时间，返回用户名。
func (s *Signer) Verify(token string) (string, error) {
	u, _, err := s.VerifyExp(token)
	return u, err
}

// VerifyExp 同 Verify，并返回会话过期时间。
func (s *Signer) VerifyExp(token string) (string, time.Time, error) {
	body, sig, ok := strings.Cut(token, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(s.mac(body))) {
		return "", time.Time{}, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return "", time.Time{}, ErrInvalid
	}
	var p payload
	if json.Unmarshal(raw, &p) != nil || p.U == "" || s.now().Unix() >= p.E {
		return "", time.Time{}, ErrInvalid
	}
	return p.U, time.Unix(p.E, 0), nil
}
