package domain

import "testing"

func TestMergeParams(t *testing.T) {
	got := MergeParams(map[string]any{"temperature": 0.1, "top_p": 0.8}, map[string]any{"temperature": 0.7})
	if got["temperature"] != 0.7 || got["top_p"] != 0.8 {
		t.Fatalf("场景应覆盖模型默认值且保留未覆盖项: %v", got)
	}
	if MergeParams(nil, map[string]any{"a": 1})["a"] != 1 {
		t.Fatal("无模型默认值时应原样返回场景参数")
	}
}
