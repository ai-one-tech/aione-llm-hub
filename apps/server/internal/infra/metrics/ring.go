// Package metrics 进程内实时指标：调用/HTTP 的分钟桶聚合、主机与运行时采样、瓶颈诊断。
package metrics

import "sort"

// ringSize 分钟桶数量，即保留 60 分钟。
const ringSize = 60

// minuteRing 以 Unix 分钟为键的环形桶；过期桶在被再次写入时惰性清零。
type minuteRing[B any] struct {
	slots [ringSize]B
	stamp [ringSize]int64
}

// at 返回 minute 对应的桶；若槽位属于旧分钟则清零后复用。
func (r *minuteRing[B]) at(minute int64) *B {
	i := int(minute % ringSize)
	if r.stamp[i] != minute {
		var zero B
		r.slots[i] = zero
		r.stamp[i] = minute
	}
	return &r.slots[i]
}

// peek 返回 minute 对应的桶，不存在（未写入或已过期）时返回 nil。
func (r *minuteRing[B]) peek(minute int64) *B {
	i := int(minute % ringSize)
	if r.stamp[i] != minute || minute == 0 {
		return nil
	}
	return &r.slots[i]
}

// each 依次访问 [to-n+1, to] 范围内存在的桶。
func (r *minuteRing[B]) each(to int64, n int, f func(b *B)) {
	for m := to - int64(n) + 1; m <= to; m++ {
		if b := r.peek(m); b != nil {
			f(b)
		}
	}
}

// histBoundsMS 延迟直方图的桶上界（毫秒），最后一个桶为溢出桶。
var histBoundsMS = [...]int64{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 20000, 60000, 120000, 600000}

const histBuckets = len(histBoundsMS) + 1

// hist 固定对数桶直方图，同时记录最小/最大值用于分位数夹取。
type hist struct {
	n        [histBuckets]int64
	count    int64
	min, max int64
}

func (h *hist) add(ms int64) {
	if ms < 0 {
		ms = 0
	}
	i := sort.Search(len(histBoundsMS), func(i int) bool { return ms <= histBoundsMS[i] })
	h.n[i]++
	if h.count == 0 || ms < h.min {
		h.min = ms
	}
	if h.count == 0 || ms > h.max {
		h.max = ms
	}
	h.count++
}

func (h *hist) merge(o *hist) {
	if o.count == 0 {
		return
	}
	for i := range h.n {
		h.n[i] += o.n[i]
	}
	if h.count == 0 || o.min < h.min {
		h.min = o.min
	}
	if h.count == 0 || o.max > h.max {
		h.max = o.max
	}
	h.count += o.count
}

// quantile 返回 q 分位数（取所在桶上界，并夹取到 [min,max]）；无样本返回 nil。
func (h *hist) quantile(q float64) *int64 {
	if h.count == 0 {
		return nil
	}
	target := int64(q*float64(h.count) + 0.9999999)
	if target < 1 {
		target = 1
	}
	var cum int64
	v := h.max
	for i, c := range h.n {
		cum += c
		if cum >= target {
			if i < len(histBoundsMS) {
				v = histBoundsMS[i]
			}
			break
		}
	}
	if v < h.min {
		v = h.min
	}
	if v > h.max {
		v = h.max
	}
	return &v
}

func ratio(num, den int64) *float64 {
	if den <= 0 {
		return nil
	}
	r := float64(num) / float64(den)
	return &r
}
