// Package provider 上游供应商适配：OpenAI 兼容（字节透传）与 Anthropic（协议转换）。
package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"aione-llm-hub/server/internal/usecase/port"
)

const (
	defaultTimeout = 10 * time.Minute
	maxErrBody     = 64 << 10
	maxRespBody    = 32 << 20
)

// httpClient 全局单例，复用连接池；不设整体 Timeout（流式由空闲计时器控制）。
var httpClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          200,
	MaxIdleConnsPerHost:   50,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ExpectContinueTimeout: time.Second,
}}

func newReq(ctx context.Context, url string, headers map[string]string, body any) (*http.Request, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return req, nil
}

func metaOf(resp *http.Response) port.ResponseMeta {
	h := make(map[string]string, len(resp.Header))
	for k, v := range resp.Header {
		if http.CanonicalHeaderKey(k) == "Set-Cookie" {
			continue
		}
		h[k] = strings.Join(v, ", ")
	}
	return port.ResponseMeta{Status: resp.StatusCode, Header: h}
}

func errFromResponse(resp *http.Response) *port.UpstreamError {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody))
	return &port.UpstreamError{Status: resp.StatusCode, Header: metaOf(resp).Header, Body: b}
}

// postJSON 非流式：整体超时 timeout，返回响应体与响应元信息。
func postJSON(parent context.Context, url string, headers map[string]string, body any, timeout time.Duration) ([]byte, port.ResponseMeta, error) {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	req, err := newReq(ctx, url, headers, body)
	if err != nil {
		return nil, port.ResponseMeta{}, &port.UpstreamError{Err: err}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, port.ResponseMeta{}, &port.UpstreamError{Err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, port.ResponseMeta{}, errFromResponse(resp)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
	if err != nil {
		return nil, port.ResponseMeta{}, &port.UpstreamError{Err: err}
	}
	return b, metaOf(resp), nil
}

// ---- 流式核心：空闲超时 + SSE 事件切分 ----

type streamCore struct {
	body     io.ReadCloser
	er       *eventReader
	timer    *time.Timer
	cancel   context.CancelFunc
	idle     time.Duration
	timedOut atomic.Bool
	meta     port.ResponseMeta
}

// openStream 发起流式请求；等待响应头的时间同样受空闲超时约束。
func openStream(parent context.Context, url string, headers map[string]string, body any, idle time.Duration) (*streamCore, error) {
	if idle <= 0 {
		idle = defaultTimeout
	}
	ctx, cancel := context.WithCancel(parent)
	sc := &streamCore{cancel: cancel, idle: idle}
	sc.timer = time.AfterFunc(idle, func() { sc.timedOut.Store(true); cancel() })
	req, err := newReq(ctx, url, headers, body)
	if err != nil {
		sc.close()
		return nil, &port.UpstreamError{Err: err}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		sc.close()
		return nil, sc.wrap(err)
	}
	if resp.StatusCode/100 != 2 {
		ue := errFromResponse(resp)
		resp.Body.Close()
		sc.close()
		return nil, ue
	}
	sc.body = resp.Body
	sc.meta = metaOf(resp)
	sc.er = &eventReader{r: bufio.NewReader(resp.Body)}
	return sc, nil
}

func (s *streamCore) wrap(err error) error {
	if s.timedOut.Load() {
		err = port.ErrIdleTimeout
	}
	return &port.UpstreamError{Err: err}
}

func (s *streamCore) next() ([]byte, error) {
	s.timer.Reset(s.idle)
	ev, err := s.er.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		return nil, s.wrap(err)
	}
	return ev, nil
}

func (s *streamCore) close() {
	s.timer.Stop()
	s.cancel()
	if s.body != nil {
		_ = s.body.Close()
	}
}

func trimBase(u string) string { return strings.TrimRight(u, "/") }
