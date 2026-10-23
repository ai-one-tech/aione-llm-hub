// Package secret 提供凭证相关的通用工具：随机串生成与脱敏。
package secret

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// RandomHex 生成 n 字节的加密安全随机串（输出长度为 2n）。
func RandomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Mask 脱敏：保留前 prefix 位与后 suffix 位，中间用 **** 替代；过短则全部掩码。
func Mask(s string, prefix, suffix int) string {
	if len(s) <= prefix+suffix+4 {
		return strings.Repeat("*", 8)
	}
	return s[:prefix] + "****" + s[len(s)-suffix:]
}
