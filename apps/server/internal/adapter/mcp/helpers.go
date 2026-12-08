package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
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

// ---- 列表查询通用：分页与关键字过滤 ----
// 各资源的 List 系工具遵循同一约定：uc.List 返回全量，工具层按参数过滤、分页。
// 直接复用 pageArgs.normalize + paginate，避免每个工具各写一套分页逻辑。

// pageArgs 分页参数（page 从 1 开始）；不同资源的默认/最大每页条数不同，由调用方在 normalize 时指定。
type pageArgs struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

func (a *pageArgs) normalize(defaultSize, maxSize int) {
	if a.Page < 1 {
		a.Page = 1
	}
	if a.PageSize < 1 {
		a.PageSize = defaultSize
	} else if a.PageSize > maxSize {
		a.PageSize = maxSize
	}
}

// mergeProps 合并多组 schema 属性；同名键以后出现的为准。
func mergeProps(groups ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, g := range groups {
		for k, v := range g {
			out[k] = v
		}
	}
	return out
}

func pageProps(defaultSize, maxSize int) map[string]any {
	return map[string]any{
		"page":     intProp("页码，默认 1"),
		"pageSize": intProp(fmt.Sprintf("每页条数，默认 %d，最大 %d", defaultSize, maxSize)),
	}
}

// paginate 对已过滤好的切片按 page/pageSize 取窗口，返回统一的列表响应（total、page、pageSize、items）。
func paginate[T any](items []T, page, pageSize int) map[string]any {
	if items == nil {
		items = []T{}
	}
	total := len(items)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return map[string]any{"total": total, "page": page, "pageSize": pageSize, "items": items[start:end]}
}

// kwMatch 关键字（已 TrimSpace）是否作为子串出现在任一候选字段中，不区分大小写；关键字为空时总是匹配。
func kwMatch(kw string, fields ...string) bool {
	if kw == "" {
		return true
	}
	kw = strings.ToLower(kw)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), kw) {
			return true
		}
	}
	return false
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
