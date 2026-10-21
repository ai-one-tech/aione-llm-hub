package provider

import (
	"bufio"
	"bytes"
	"io"
)

// eventReader 按空行切分 SSE 事件，返回事件原始字节（含结尾空行）。
// 行缓冲：一个 chunk 可能含半行或多个事件，由 bufio 按行重组。
type eventReader struct{ r *bufio.Reader }

func (e *eventReader) next() ([]byte, error) {
	var buf bytes.Buffer
	for {
		line, err := e.r.ReadBytes('\n')
		if len(line) > 0 {
			if len(bytes.TrimRight(line, "\r\n")) == 0 {
				if buf.Len() == 0 {
					continue // 事件之间多余的空行
				}
				buf.Write(line)
				return buf.Bytes(), nil
			}
			buf.Write(line)
		}
		if err != nil {
			if err == io.EOF && buf.Len() > 0 {
				return buf.Bytes(), nil // 末尾无空行的残余事件
			}
			return nil, err
		}
	}
}

// parseEvent 提取事件名与 data 载荷（多行 data 以换行连接）。注释行与其他字段忽略。
func parseEvent(ev []byte) (name string, data []byte) {
	var parts [][]byte
	for _, line := range bytes.Split(ev, []byte("\n")) {
		line = bytes.TrimRight(line, "\r")
		switch {
		case bytes.HasPrefix(line, []byte("event:")):
			name = string(bytes.TrimSpace(line[6:]))
		case bytes.HasPrefix(line, []byte("data:")):
			parts = append(parts, bytes.TrimSpace(line[5:]))
		}
	}
	return name, bytes.Join(parts, []byte("\n"))
}
