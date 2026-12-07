package secret

import (
	"errors"
	"strings"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	enc, err := Seal("p", "key-1", "mcp_secret-token")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(enc, "mcp_secret") {
		t.Fatal("密文不应含明文")
	}
	got, err := Open("p", "key-1", enc)
	if err != nil || got != "mcp_secret-token" {
		t.Fatalf("往返失败: %q %v", got, err)
	}
	enc2, _ := Seal("p", "key-1", "mcp_secret-token")
	if enc == enc2 {
		t.Fatal("每次加密应使用不同 nonce")
	}
}

func TestOpenFailures(t *testing.T) {
	enc, _ := Seal("p", "key-1", "x")
	if _, err := Open("p", "key-2", enc); !errors.Is(err, ErrOpen) {
		t.Fatalf("错误密钥应失败: %v", err)
	}
	if _, err := Open("other", "key-1", enc); !errors.Is(err, ErrOpen) {
		t.Fatalf("不同 purpose 应失败: %v", err)
	}
	tampered := enc[:len(enc)-2] + "AA"
	if _, err := Open("p", "key-1", tampered); !errors.Is(err, ErrOpen) {
		t.Fatalf("篡改应失败: %v", err)
	}
	for _, bad := range []string{"", "!!!", "QQ"} {
		if _, err := Open("p", "key-1", bad); !errors.Is(err, ErrOpen) {
			t.Fatalf("非法输入 %q 应失败: %v", bad, err)
		}
	}
}
