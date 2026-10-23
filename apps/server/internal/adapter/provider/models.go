package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/usecase/port"
)

const listModelsTimeout = 20 * time.Second

type remoteModelList struct {
	Data []struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"data"`
	HasMore bool   `json:"has_more"`
	LastID  string `json:"last_id"`
}

func getJSON(ctx context.Context, url string, headers map[string]string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, listModelsTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, &port.UpstreamError{Err: err}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, &port.UpstreamError{Err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, errFromResponse(resp)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
	if err != nil {
		return nil, &port.UpstreamError{Err: err}
	}
	return b, nil
}

// ListModels 拉取上游模型清单：OpenAI 兼容为 GET {base}/models；Anthropic 为 GET {base}/v1/models（分页）。
func (Factory) ListModels(ctx context.Context, providerType, baseURL, credential string) ([]port.RemoteModel, error) {
	base := trimBase(baseURL)
	var out []port.RemoteModel
	seen := map[string]bool{}
	add := func(l *remoteModelList) {
		for _, m := range l.Data {
			id := strings.TrimSpace(m.ID)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			name := strings.TrimSpace(m.DisplayName)
			if name == "" {
				name = id
			}
			out = append(out, port.RemoteModel{ID: id, Name: name})
		}
	}

	switch providerType {
	case domain.ProviderOpenAICompatible:
		b, err := getJSON(ctx, base+"/models", openAIHeaders(credential))
		if err != nil {
			return nil, err
		}
		var l remoteModelList
		if err := json.Unmarshal(b, &l); err != nil {
			return nil, &port.UpstreamError{Err: err}
		}
		add(&l)
	case domain.ProviderAnthropic:
		url := base + "/v1/models"
		if strings.HasSuffix(base, "/v1") {
			url = base + "/models"
		}
		after := ""
		for page := 0; page < 20; page++ { // 防御：最多翻 20 页
			u := url + "?limit=1000"
			if after != "" {
				u += "&after_id=" + after
			}
			b, err := getJSON(ctx, u, anthHeaders(credential))
			if err != nil {
				return nil, err
			}
			var l remoteModelList
			if err := json.Unmarshal(b, &l); err != nil {
				return nil, &port.UpstreamError{Err: err}
			}
			add(&l)
			if !l.HasMore || l.LastID == "" {
				break
			}
			after = l.LastID
		}
	default:
		return nil, &port.UpstreamError{Err: io.ErrUnexpectedEOF}
	}
	return out, nil
}
