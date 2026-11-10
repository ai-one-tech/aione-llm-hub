package metrics

import "testing"

func TestRingLazyReset(t *testing.T) {
	var r minuteRing[int]
	*r.at(100) = 5
	if r.peek(100) == nil || *r.peek(100) != 5 {
		t.Fatal("应可读取")
	}
	if r.peek(160) != nil {
		t.Fatal("同槽位不同分钟不应可见")
	}
	if *r.at(160) != 0 {
		t.Fatal("复用槽位应清零")
	}
	if r.peek(100) != nil {
		t.Fatal("旧分钟应过期")
	}
}

func TestHistQuantileEmpty(t *testing.T) {
	var h hist
	if h.quantile(0.5) != nil {
		t.Fatal("空直方图应返回 nil")
	}
}
