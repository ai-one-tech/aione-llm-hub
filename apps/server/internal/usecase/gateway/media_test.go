package gateway

import (
	"strings"
	"testing"
)

func TestMediaRefOf(t *testing.T) {
	long := strings.Repeat("A", 200)
	cases := []struct {
		name string
		part map[string]any
	}{
		{"image 顶层 x_source_url", map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64," + long}, "x_source_url": "https://a/x.png"}},
		{"audio", map[string]any{"type": "input_audio", "input_audio": map[string]any{"data": long, "format": "mp3"}}},
		{"file 内层 x_source_url", map[string]any{"type": "file", "file": map[string]any{"file_data": "data:application/pdf;base64," + long, "filename": "a.pdf", "x_source_url": "https://a/a.pdf"}}},
	}
	r := mediaRefOf(cases[0].part)
	if r.Source != "https://a/x.png" || r.Mime != "image/png" || r.Type != "image_url" {
		t.Fatalf("image: %+v", r)
	}
	r = mediaRefOf(cases[1].part)
	if r.Mime != "audio/mp3" || r.Bytes != 200 || r.Source != "" {
		t.Fatalf("audio: %+v", r)
	}
	r = mediaRefOf(cases[2].part)
	if r.Source != "https://a/a.pdf" || r.Mime != "application/pdf" || r.Name != "a.pdf" {
		t.Fatalf("file: %+v", r)
	}
	r = mediaRefOf(map[string]any{"type": "video_url", "video_url": map[string]any{"url": "https://v/1.mp4"}})
	if r.Source != "https://v/1.mp4" {
		t.Fatalf("video: %+v", r)
	}
	r = mediaRefOf(map[string]any{"type": "input_file", "file_id": "file-1", "filename": "b.pdf"})
	if r.FileID != "file-1" || r.Name != "b.pdf" {
		t.Fatalf("input_file: %+v", r)
	}
}

func TestStripMediaExt(t *testing.T) {
	file := map[string]any{"file_data": "data:application/pdf;base64,AA", "x_source_url": "https://a/a.pdf"}
	msgs := []map[string]any{{"role": "user", "content": []any{
		map[string]any{"type": "text", "text": "hi"},
		map[string]any{"type": "image_url", "image_url": map[string]any{"url": "u"}, "x_source_url": "https://a/x.png"},
		map[string]any{"type": "file", "file": file},
	}}}
	out := stripMediaExt(msgs)
	parts := out[0]["content"].([]any)
	if _, ok := parts[1].(map[string]any)["x_source_url"]; ok {
		t.Fatal("顶层 x_source_url 未剥离")
	}
	if _, ok := parts[2].(map[string]any)["file"].(map[string]any)["x_source_url"]; ok {
		t.Fatal("内层 x_source_url 未剥离")
	}
	if _, ok := file["x_source_url"]; !ok {
		t.Fatal("不应修改入参")
	}
}

func TestRedactDataURLs(t *testing.T) {
	long := strings.Repeat("A", 300)
	in := `{"a":{"type":"input_audio","input_audio":{"data":"` + long + `","format":"wav"}},"b":"data:video/mp4;base64,` + long + `","c":{"data":"short"}}`
	out := RedactDataURLs(in)
	if strings.Contains(out, long) {
		t.Fatalf("base64 未脱敏: %s", out)
	}
	if !strings.Contains(out, `"short"`) || !strings.Contains(out, `"format":"wav"`) {
		t.Fatalf("误伤其他字段: %s", out)
	}
}
