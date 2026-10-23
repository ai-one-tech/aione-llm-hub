// Package mask 提供敏感配置的脱敏展示与占位符识别。
package mask

import (
	"net/url"
	"strings"
)

const (
	pwdMask    = "******"
	hostMask   = "***"
	secretMask = "****"
)

// Secret 保留首尾各 2 个字符，中间替换为固定 ****；长度不足 9 个字符时整体替换。
func Secret(s string) string {
	r := []rune(s)
	if len(r) < 9 {
		return secretMask
	}
	return string(r[:2]) + secretMask + string(r[len(r)-2:])
}

// HasSecretPlaceholder 判断值是否带有 Secret 的脱敏占位。
func HasSecretPlaceholder(s string) bool { return strings.Contains(s, secretMask) }

func maskHost(h string) string {
	r := []rune(h)
	if len(r) < 5 {
		return hostMask
	}
	return string(r[:2]) + hostMask + string(r[len(r)-2:])
}

// DatabaseURL 脱敏连接串：密码替换为 ******，服务器地址保留首尾各 2 个字符、中间替换为 ***。
// 无法按 postgres URL 解析时整体替换为 ****，避免泄露。
func DatabaseURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		return secretMask
	}
	if u.User != nil {
		if _, ok := u.User.Password(); ok {
			u.User = url.UserPassword(u.User.Username(), pwdMask)
		}
	}
	host := maskHost(u.Hostname())
	if strings.Contains(u.Hostname(), ":") { // IPv6
		host = hostMask
	}
	u.Host = host
	if p := u.Port(); p != "" {
		u.Host = host + ":" + p
	}
	if q := u.Query(); q.Has("password") {
		q.Set("password", pwdMask)
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// HasURLPlaceholder 判断连接串是否仍含脱敏占位（密码为 ******、服务器地址含 ***）。
func HasURLPlaceholder(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.User != nil {
		if p, ok := u.User.Password(); ok && p == pwdMask {
			return true
		}
	}
	if u.Query().Get("password") == pwdMask {
		return true
	}
	return strings.Contains(u.Hostname(), hostMask)
}

// RedactError 把错误文本里出现的已知敏感值（密码、令牌等）替换为 ******，
// 并脱敏文本中可能内嵌的 postgres 连接串。空值被忽略。
func RedactError(err error, secrets ...string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	for _, s := range secrets {
		if s != "" {
			msg = strings.ReplaceAll(msg, s, pwdMask)
			// 连接串里的密码可能被 URL 编码
			if esc := url.QueryEscape(s); esc != s {
				msg = strings.ReplaceAll(msg, esc, pwdMask)
			}
		}
	}
	fields := strings.Fields(msg)
	for i, f := range fields {
		if strings.HasPrefix(f, "postgres://") || strings.HasPrefix(f, "postgresql://") {
			fields[i] = DatabaseURL(f)
		}
	}
	return strings.Join(fields, " ")
}
