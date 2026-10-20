package domain

import (
	"errors"
	"testing"
)

func TestValidateTemplateUndeclared(t *testing.T) {
	msgs := []PromptMessage{{Role: "user", Content: "hi {{name}}"}}
	if err := ValidateTemplate(msgs, nil); err == nil {
		t.Fatal("未声明变量应失败")
	}
	if err := ValidateTemplate(msgs, []VariableDef{{Name: "name"}}); err != nil {
		t.Fatal(err)
	}
}

func TestRenderDefaultsAndRequired(t *testing.T) {
	def := "世界"
	defs := []VariableDef{{Name: "a", Required: true}, {Name: "b", Default: &def}}
	msgs := []PromptMessage{{Role: "user", Content: "{{ a }} 你好 {{b}}"}}

	out, err := Render(msgs, defs, map[string]any{"a": "X"})
	if err != nil || out[0].Content != "X 你好 世界" {
		t.Fatalf("out=%v err=%v", out, err)
	}
	var me *MissingVariableError
	if _, err := Render(msgs, defs, map[string]any{}); !errors.As(err, &me) || me.Names[0] != "a" {
		t.Fatalf("应缺少 a: %v", err)
	}
}

func TestRenderNonStringVariable(t *testing.T) {
	defs := []VariableDef{{Name: "o", Required: true}}
	out, _ := Render([]PromptMessage{{Role: "user", Content: "{{o}}"}}, defs, map[string]any{"o": map[string]any{"k": 1}})
	if out[0].Content != `{"k":1}` {
		t.Fatalf("got %s", out[0].Content)
	}
}
