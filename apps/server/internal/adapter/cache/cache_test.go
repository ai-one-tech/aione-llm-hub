package cache

import (
	"testing"
	"time"
)

func TestTTLHitInvalidateExpire(t *testing.T) {
	now := time.Now()
	c := NewTTL[string, int](time.Minute)
	c.now = func() time.Time { return now }

	c.Set("a", 1)
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Fatal("应命中")
	}
	c.Delete("a")
	if _, ok := c.Get("a"); ok {
		t.Fatal("失效后应未命中")
	}
	c.Set("b", 2)
	now = now.Add(2 * time.Minute)
	if _, ok := c.Get("b"); ok {
		t.Fatal("过期后应未命中")
	}
}

func TestDeleteIf(t *testing.T) {
	c := NewTTL[string, int](time.Minute)
	c.Set("x1", 1)
	c.Set("y1", 2)
	c.DeleteIf(func(k string) bool { return k[0] == 'x' })
	if _, ok := c.Get("x1"); ok {
		t.Fatal("x1 应被删除")
	}
	if _, ok := c.Get("y1"); !ok {
		t.Fatal("y1 应保留")
	}
}
