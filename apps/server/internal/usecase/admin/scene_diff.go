package admin

import (
	"reflect"

	"aione-llm-hub/server/internal/domain"
)

// DiffVersions 对比提示词、变量、参数、模型、降级、超时与重试。
func DiffVersions(a, b *domain.SceneVersion) []VersionDiff {
	fields := []struct {
		name string
		a, b any
	}{
		{"promptTemplate", a.Messages, b.Messages},
		{"variableDefs", a.Variables, b.Variables},
		{"params", a.Params, b.Params},
		{"modelId", a.ModelID, b.ModelID},
		{"fallbackModelId", ptrVal(a.FallbackModelID), ptrVal(b.FallbackModelID)},
		{"timeoutMs", a.TimeoutMS, b.TimeoutMS},
		{"retryTimes", a.RetryTimes, b.RetryTimes},
	}
	out := make([]VersionDiff, 0, len(fields))
	for _, f := range fields {
		out = append(out, VersionDiff{Field: f.name, A: f.a, B: f.b, Different: !reflect.DeepEqual(f.a, f.b)})
	}
	return out
}

func ptrVal(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}
