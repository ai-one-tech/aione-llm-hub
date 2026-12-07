package domain

import "testing"

func f(v float64) *float64 { return &v }

func TestCalcCost(t *testing.T) {
	cases := []struct {
		name                  string
		p                     Pricing
		prompt, comp, hit, wr int
		want                  float64
	}{
		{"无缓存", Pricing{Input: 2, Output: 8}, 1000, 500, 0, 0, 0.006},
		{"缓存命中", Pricing{Input: 12, Output: 36, CacheHit: f(1.5)}, 1000, 500, 800, 0, 0.0216},
		{"缓存单价为空回落输入价", Pricing{Input: 10, Output: 0}, 1000, 0, 800, 100, 0.01},
		{"缓存创建", Pricing{Input: 10, CacheWrite: f(12.5)}, 1000, 0, 0, 100, 0.01025},
		{"缓存之和超过 prompt 截断", Pricing{Input: 10, CacheHit: f(1), CacheWrite: f(2)}, 100, 0, 80, 80, 0.00012},
		{"未定价", Pricing{}, 1000, 500, 100, 0, 0},
		{"零 token", Pricing{Input: 2, Output: 8}, 0, 0, 0, 0, 0},
		{"6 位舍入", Pricing{Input: 0.0001}, 1, 0, 0, 0, 0},
	}
	for _, c := range cases {
		if got := CalcCost(c.p.Resolve(), c.prompt, c.comp, c.hit, c.wr); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestValidPrice(t *testing.T) {
	for v, ok := range map[float64]bool{0: true, 12.3456: true, 1_000_000: true, -1: false, 1_000_001: false, 1.23456: false} {
		if ValidPrice(v) != ok {
			t.Errorf("ValidPrice(%v) != %v", v, ok)
		}
	}
}
