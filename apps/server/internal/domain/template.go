package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var varRe = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// MissingVariableError 必填变量缺失。
type MissingVariableError struct{ Names []string }

func (e *MissingVariableError) Error() string {
	return "缺少必填变量: " + strings.Join(e.Names, ", ")
}

// ExtractVariables 提取模板中使用的变量名（去重、有序）。
func ExtractVariables(msgs []PromptMessage) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range msgs {
		for _, g := range varRe.FindAllStringSubmatch(m.Content, -1) {
			if !seen[g[1]] {
				seen[g[1]] = true
				out = append(out, g[1])
			}
		}
	}
	sort.Strings(out)
	return out
}

// ValidateTemplate 校验模板：非空、角色合法、使用的变量均已声明、变量定义名不重复。
func ValidateTemplate(msgs []PromptMessage, defs []VariableDef) error {
	if len(msgs) == 0 {
		return fmt.Errorf("提示词模板不能为空")
	}
	for i, m := range msgs {
		switch m.Role {
		case "system", "user", "assistant":
		default:
			return fmt.Errorf("第 %d 条消息的 role 非法: %q", i+1, m.Role)
		}
	}
	declared := map[string]bool{}
	for _, d := range defs {
		if d.Name == "" || !varRe.MatchString("{{"+d.Name+"}}") {
			return fmt.Errorf("变量名非法: %q", d.Name)
		}
		if declared[d.Name] {
			return fmt.Errorf("变量重复声明: %s", d.Name)
		}
		declared[d.Name] = true
	}
	for _, name := range ExtractVariables(msgs) {
		if !declared[name] {
			return fmt.Errorf("模板使用了未声明的变量: %s", name)
		}
	}
	return nil
}

func stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return fmt.Sprint(t)
		}
		return string(b)
	}
}

// Render 以变量值渲染模板：未提供时使用默认值；必填且无值则返回 MissingVariableError。
// 非字符串值（对象、数组、数字）序列化为 JSON 文本。
func Render(msgs []PromptMessage, defs []VariableDef, vars map[string]any) ([]PromptMessage, error) {
	values := make(map[string]string, len(defs))
	var missing []string
	for _, d := range defs {
		if v, ok := vars[d.Name]; ok && v != nil {
			values[d.Name] = stringify(v)
			continue
		}
		if d.Default != nil {
			values[d.Name] = *d.Default
			continue
		}
		if d.Required {
			missing = append(missing, d.Name)
			continue
		}
		values[d.Name] = ""
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, &MissingVariableError{Names: missing}
	}
	out := make([]PromptMessage, len(msgs))
	for i, m := range msgs {
		out[i] = PromptMessage{Role: m.Role, Content: varRe.ReplaceAllStringFunc(m.Content, func(s string) string {
			return values[varRe.FindStringSubmatch(s)[1]]
		})}
	}
	return out, nil
}
