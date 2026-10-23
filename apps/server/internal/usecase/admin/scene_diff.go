package admin

import (
	"bytes"
	"encoding/json"

	"aione-llm-hub/server/internal/domain"
)

// diffFields 版本可比对的配置字段（顺序即展示顺序）。
type diffField struct {
	name  string // 接口字段名
	label string // 变更摘要用的中文名
	a, b  any
}

func diffFields(a, b *domain.SceneVersion) []diffField {
	return []diffField{
		{"promptTemplate", "提示词模板", nonNilSlice(a.Messages), nonNilSlice(b.Messages)},
		{"variableDefs", "变量定义", nonNilSlice(a.Variables), nonNilSlice(b.Variables)},
		{"params", "调用参数", nonNilMap(a.Params), nonNilMap(b.Params)},
		{"modelId", "主模型", a.ModelID, b.ModelID},
		{"fallbackModelId", "降级模型", ptrVal(a.FallbackModelID), ptrVal(b.FallbackModelID)},
		{"timeoutMs", "超时", a.TimeoutMS, b.TimeoutMS},
		{"retryTimes", "重试次数", a.RetryTimes, b.RetryTimes},
	}
}

// DiffVersions 对比提示词、变量、参数、模型、降级、超时与重试。
func DiffVersions(a, b *domain.SceneVersion) []VersionDiff {
	fields := diffFields(a, b)
	out := make([]VersionDiff, 0, len(fields))
	for _, f := range fields {
		out = append(out, VersionDiff{Field: f.name, A: f.a, B: f.b, Different: !sameJSON(f.a, f.b)})
	}
	return out
}

// ChangedFields 返回 b 相对 a 发生变化的字段中文名；a 为空表示首个版本。
func ChangedFields(a, b *domain.SceneVersion) []string {
	if a == nil {
		return nil
	}
	var out []string
	for _, f := range diffFields(a, b) {
		if !sameJSON(f.a, f.b) {
			out = append(out, f.label)
		}
	}
	return out
}

// SameContent 两个版本的配置内容是否完全一致（备注、创建人等元数据不参与比较）。
func SameContent(a, b *domain.SceneVersion) bool {
	return len(ChangedFields(a, b)) == 0
}

// sameJSON 以 JSON 序列化结果比较，规避 nil 与空切片、数字类型等差异。
func sameJSON(a, b any) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ja, jb)
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func nonNilMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func ptrVal(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}
