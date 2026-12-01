package gateway

import (
	"regexp"
	"strconv"
	"strings"

	"aione-llm-hub/server/internal/domain"
)

// ImageSourceField 调用方在多媒体内容片段（图片、音频、视频、文件）上附带的扩展字段：媒体原始地址（http/https）。
// 可放在片段顶层，也可放在 image_url / file 等内层对象里。网关转发上游前剥离（上游可能拒绝未知字段），
// 调用日志只保留该地址而不保留 base64，供评测回放时重新下载。
const ImageSourceField = "x_source_url"

var (
	// dataURLRe 匹配 JSON 文本中的 data URL（base64 媒体内容）。
	dataURLRe = regexp.MustCompile(`data:([A-Za-z0-9.+/-]*);base64,[A-Za-z0-9+/=_-]*`)
	// rawBase64Re 匹配没有 data: 前缀的 base64 字段：input_audio.data、Anthropic source.data、file_data。
	rawBase64Re = regexp.MustCompile(`("(?:data|file_data)"\s*:\s*")([A-Za-z0-9+/=_-]{128,})"`)
)

// RedactDataURLs 把文本中的 base64 媒体内容替换为仅含 mime 与长度的占位，避免调试日志存下整个文件。
func RedactDataURLs(s string) string {
	if strings.Contains(s, ";base64,") {
		s = dataURLRe.ReplaceAllStringFunc(s, func(m string) string {
			sub := dataURLRe.FindStringSubmatch(m)
			return "data:" + sub[1] + ";base64,<omitted " + strconv.Itoa(len(m)) + " chars>"
		})
	}
	return rawBase64Re.ReplaceAllStringFunc(s, func(m string) string {
		sub := rawBase64Re.FindStringSubmatch(m)
		return sub[1] + "<omitted " + strconv.Itoa(len(sub[2])) + " chars>\""
	})
}

// mediaInnerKey 各多媒体片段类型承载内容的内层字段；input_file 的字段直接在片段顶层，内层键为空。
var mediaInnerKey = map[string]string{
	"image_url":   "image_url",
	"input_image": "image_url",
	"audio_url":   "audio_url",
	"video_url":   "video_url",
	"input_audio": "input_audio",
	"file":        "file",
	"input_file":  "",
}

// IsMediaPart 是否为多媒体内容片段（图片、音频、视频、文件）。
func IsMediaPart(part map[string]any) bool {
	t, _ := part["type"].(string)
	_, ok := mediaInnerKey[t]
	return ok
}

// mediaInner 取片段的内层对象：file / input_audio 等为对象字段，input_file 为片段自身，字符串形式返回 nil。
func mediaInner(part map[string]any) map[string]any {
	t, _ := part["type"].(string)
	key, ok := mediaInnerKey[t]
	if !ok {
		return nil
	}
	if key == "" {
		return part
	}
	m, _ := part[key].(map[string]any)
	return m
}

func strOf(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// mediaURLOf 取片段中的媒体地址：image_url / video_url 等可为字符串或 {"url": ...}，file 取 file_data 或 file_url。
func mediaURLOf(part map[string]any) string {
	t, _ := part["type"].(string)
	key := mediaInnerKey[t]
	inner := mediaInner(part)
	switch t {
	case "input_audio":
		return ""
	case "file", "input_file":
		if u := strOf(inner, "file_data"); u != "" {
			return u
		}
		return strOf(inner, "file_url")
	}
	if s, ok := part[key].(string); ok {
		return s
	}
	return strOf(inner, "url")
}

// mediaSourceOf 取扩展字段 x_source_url：先看片段顶层，再看内层对象。
func mediaSourceOf(part map[string]any) string {
	if s := strings.TrimSpace(strOf(part, ImageSourceField)); s != "" {
		return s
	}
	return strings.TrimSpace(strOf(mediaInner(part), ImageSourceField))
}

// mediaRefOf 提取媒体片段的日志引用：优先取扩展字段的原始地址；没有时若 url 本身是 http(s) 则用它；base64 内容不保留。
func mediaRefOf(part map[string]any) domain.ImageRef {
	t, _ := part["type"].(string)
	ref := domain.ImageRef{Type: t}
	url := mediaURLOf(part)
	inner := mediaInner(part)
	if src := mediaSourceOf(part); src != "" {
		ref.Source = src
	} else if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
		ref.Source = url
	}
	switch {
	case strings.HasPrefix(url, "data:"):
		if i := strings.Index(url, ";"); i > 5 {
			ref.Mime = url[5:i]
		}
		ref.Bytes = len(url)
	case t == "input_audio":
		ref.Bytes = len(strOf(inner, "data"))
		if f := strOf(inner, "format"); f != "" {
			ref.Mime = "audio/" + f
		}
	case (t == "file" || t == "input_file") && !strings.HasPrefix(url, "http"):
		ref.Bytes = len(url) // file_data 不带 data: 前缀时即纯 base64
	}
	if t == "file" || t == "input_file" {
		ref.Name = strOf(inner, "filename")
		ref.FileID = strOf(inner, "file_id")
	}
	return ref
}

// upstreamMediaPart 复制媒体片段并去掉网关扩展字段（顶层与内层），不修改调用方传入的原片段。
func upstreamMediaPart(part map[string]any) map[string]any {
	out := withoutSourceField(part)
	if key := mediaInnerKey[strOf(part, "type")]; key != "" {
		if inner, ok := part[key].(map[string]any); ok {
			out[key] = withoutSourceField(inner)
		}
	}
	return out
}

func withoutSourceField(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k != ImageSourceField {
			out[k] = v
		}
	}
	return out
}

// stripMediaExt 返回去掉媒体片段扩展字段后的消息副本；不含内容片段数组的消息原样返回，不修改入参。
func stripMediaExt(msgs []map[string]any) []map[string]any {
	out := make([]map[string]any, len(msgs))
	for i, m := range msgs {
		parts, ok := m["content"].([]any)
		if !ok {
			out[i] = m
			continue
		}
		cp := make(map[string]any, len(m))
		for k, v := range m {
			cp[k] = v
		}
		np := make([]any, len(parts))
		for j, p := range parts {
			if pm, ok := p.(map[string]any); ok && IsMediaPart(pm) {
				np[j] = upstreamMediaPart(pm)
			} else {
				np[j] = p
			}
		}
		cp["content"] = np
		out[i] = cp
	}
	return out
}

// mediaRefs 汇总本次调用带的媒体引用：变量模式取 MediaParts，原样转发模式取原始消息里的媒体片段。
func mediaRefs(in Input) []domain.ImageRef {
	var refs []domain.ImageRef
	for _, p := range in.MediaParts {
		refs = append(refs, mediaRefOf(p))
	}
	for _, m := range in.RawMessages {
		parts, _ := m["content"].([]any)
		for _, p := range parts {
			if pm, ok := p.(map[string]any); ok && IsMediaPart(pm) {
				refs = append(refs, mediaRefOf(pm))
			}
		}
	}
	return refs
}

// withMedia 把媒体片段挂到渲染后的最后一条 user 消息上（content 变为 [text, 媒体片段...]）；
// 渲染结果里没有 user 消息时追加一条只含媒体的 user 消息。
// textType 为文本片段的类型：chat 协议为 text，Responses 协议为 input_text。
func withMedia(rendered []domain.PromptMessage, media []map[string]any, textType string) []any {
	out := make([]any, 0, len(rendered)+1)
	last := -1
	for i, m := range rendered {
		if m.Role == "user" {
			last = i
		}
	}
	parts := make([]any, 0, len(media)+1)
	for _, p := range media {
		parts = append(parts, upstreamMediaPart(p))
	}
	for i, m := range rendered {
		if i == last {
			out = append(out, map[string]any{"role": "user", "content": append([]any{map[string]any{"type": textType, "text": m.Content}}, parts...)})
			continue
		}
		out = append(out, m)
	}
	if last < 0 {
		out = append(out, map[string]any{"role": "user", "content": parts})
	}
	return out
}
