package domain

import "math"

// MaxPrice 单价上限（元 / 百万 token）。
const MaxPrice = 1_000_000

// Pricing 模型单价（元 / 百万 token）。缓存两项为 nil 时回落到输入价。
type Pricing struct {
	Input      float64  `json:"input"`
	Output     float64  `json:"output"`
	CacheHit   *float64 `json:"cacheHit"`   // 缓存命中；null = 同输入价
	CacheWrite *float64 `json:"cacheWrite"` // 缓存创建；null = 同输入价
}

// Valid 校验四项单价（缓存项可为 nil）。
func (p Pricing) Valid() bool {
	if !ValidPrice(p.Input) || !ValidPrice(p.Output) {
		return false
	}
	for _, v := range []*float64{p.CacheHit, p.CacheWrite} {
		if v != nil && !ValidPrice(*v) {
			return false
		}
	}
	return true
}

// ResolvedPrice 已解析回落的实际单价，用于日志快照。
type ResolvedPrice struct {
	Input, Output, CacheHit, CacheWrite float64
}

// Resolve 将缓存单价为空的项回落到输入价。
func (p Pricing) Resolve() ResolvedPrice {
	r := ResolvedPrice{Input: p.Input, Output: p.Output, CacheHit: p.Input, CacheWrite: p.Input}
	if p.CacheHit != nil {
		r.CacheHit = *p.CacheHit
	}
	if p.CacheWrite != nil {
		r.CacheWrite = *p.CacheWrite
	}
	return r
}

// CalcCost 按 token 构成计算费用（元），保留 6 位小数。
// prompt 含缓存 token；缓存 token 之和超过 prompt 时按 prompt 截断。
func CalcCost(p ResolvedPrice, prompt, completion, cacheHit, cacheWrite int) float64 {
	clamp := func(v int) int {
		if v < 0 {
			return 0
		}
		return v
	}
	prompt, completion = clamp(prompt), clamp(completion)
	hit := min(clamp(cacheHit), prompt)
	write := min(clamp(cacheWrite), prompt-hit)
	plain := prompt - hit - write
	total := float64(plain)*p.Input + float64(hit)*p.CacheHit + float64(write)*p.CacheWrite + float64(completion)*p.Output
	return math.Round(total/1e6*1e6) / 1e6
}

// ValidPrice 单价合法：0 ≤ v ≤ MaxPrice 且最多 4 位小数。
func ValidPrice(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > MaxPrice {
		return false
	}
	return math.Abs(v*1e4-math.Round(v*1e4)) < 1e-6
}
