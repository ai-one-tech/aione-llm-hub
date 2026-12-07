package mcp

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"

	"aione-llm-hub/server/internal/pkg/apperr"
)

// args 把工具参数解码到 dst；未知字段忽略，类型不符返回 400（以工具错误形式回给客户端）。
func args(raw json.RawMessage, dst any) error {
	if err := json.Unmarshal(raw, dst); err != nil {
		return apperr.BadRequest("参数格式错误: " + err.Error())
	}
	return nil
}

// view 把值转为对外输出：经 JSON 往返后，对象键首字母小写（domain 结构体无 json tag 时得到 lowerCamel）。
// 注意：含敏感字段的结构体必须先映射为专用输出结构，不得直接传入。
func view(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var x any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if dec.Decode(&x) != nil {
		return nil
	}
	return lowerKeys(x)
}

func lowerKeys(x any) any {
	switch t := x.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, v := range t {
			out[lowerFirst(k)] = lowerKeys(v)
		}
		return out
	case []any:
		for i := range t {
			t[i] = lowerKeys(t[i])
		}
		return t
	}
	return x
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	// ID、URL 等连续大写前缀整体小写：ID→id，BaseURL→baseURL（仅首字母小写）
	if len(r) >= 2 && unicode.IsUpper(r[0]) && unicode.IsUpper(r[1]) && (len(r) == 2 || !unicode.IsLower(r[2])) {
		return strings.ToLower(s)
	}
	r[0] = unicode.ToLower(r[0])
	out := string(r)
	for _, suf := range [][2]string{{"ID", "Id"}, {"URL", "Url"}, {"MS", "Ms"}} { // 与管理端 DTO 命名一致
		if strings.HasSuffix(out, suf[0]) && len(out) > len(suf[0]) {
			return strings.TrimSuffix(out, suf[0]) + suf[1]
		}
	}
	return out
}

// ---- JSON Schema 构造 ----

type schema = map[string]any

func obj(props map[string]any, required ...string) schema {
	if props == nil { // nil map 会序列化为 null，严格的 MCP 客户端会拒绝整个工具列表
		props = map[string]any{}
	}
	s := schema{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string) schema  { return schema{"type": "string", "description": desc} }
func intProp(desc string) schema  { return schema{"type": "integer", "description": desc} }
func boolProp(desc string) schema { return schema{"type": "boolean", "description": desc} }
func objProp(desc string) schema  { return schema{"type": "object", "description": desc} }
func enumProp(desc string, vals ...string) schema {
	return schema{"type": "string", "description": desc, "enum": vals}
}
func arrProp(desc string, item schema) schema {
	return schema{"type": "array", "description": desc, "items": item}
}
