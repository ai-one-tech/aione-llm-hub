package audit

import (
	"reflect"
	"testing"
)

func TestRedact_MasksSensitiveKeys(t *testing.T) {
	in := map[string]any{
		"username": "a",
		"password": "x",
		"nested":   map[string]any{"apiKey": "k", "ok": 1},
	}
	out := Redact(in)
	if out["password"] != "***" {
		t.Fatalf("password 未脱敏: %v", out["password"])
	}
	n := out["nested"].(map[string]any)
	if n["apiKey"] != "***" || n["ok"] != 1 {
		t.Fatalf("嵌套脱敏错误: %v", n)
	}
	if out["username"] != "a" {
		t.Fatalf("普通字段被改动: %v", out["username"])
	}
	if in["password"] != "x" || in["nested"].(map[string]any)["apiKey"] != "k" {
		t.Fatal("原 map 被修改")
	}
}

func TestChangedFields(t *testing.T) {
	got := ChangedFields(map[string]any{"a": 1, "b": 2}, map[string]any{"a": 1, "b": 3, "c": 4})
	if !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Fatalf("got %v", got)
	}
}
