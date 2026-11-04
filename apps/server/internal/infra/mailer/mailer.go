// Package mailer 通过 Resend 兼容的 HTTP 接口发送邮件；未配置时仅记日志（便于本地开发）。
package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Config 邮件服务配置；Endpoint / APIKey / FromAddress 任一为空视为未配置。
type Config struct {
	Endpoint    string
	APIKey      string
	FromAddress string
	FromName    string
}

func (c Config) provisioned() bool {
	return c.Endpoint != "" && c.APIKey != "" && c.FromAddress != ""
}

type Mailer struct {
	cfg    Config
	client *http.Client
}

func New(cfg Config) *Mailer {
	return &Mailer{cfg: cfg, client: &http.Client{Timeout: 10 * time.Second}}
}

// Send 发送一封邮件。未配置服务时记日志并视为成功，不输出正文。
func (m *Mailer) Send(ctx context.Context, to, subject, html, text string) error {
	if !m.cfg.provisioned() {
		slog.Info("邮件服务未配置，跳过真实发送", "to", to, "subject", subject, "text", text)
		return nil
	}
	from := m.cfg.FromAddress
	if m.cfg.FromName != "" {
		from = fmt.Sprintf("%s <%s>", m.cfg.FromName, m.cfg.FromAddress)
	}
	body, _ := json.Marshal(map[string]any{"from": from, "to": []string{to}, "subject": subject, "html": html, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(m.cfg.Endpoint, "/")+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("邮件服务调用失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return fmt.Errorf("邮件服务返回 %d: %s", resp.StatusCode, b)
	}
	return nil
}

// Configured 邮件服务是否已配置；未配置时 Send 只记日志，调用方据此判断邮件是否真的发出。
func (m *Mailer) Configured() bool { return m.cfg.provisioned() }
