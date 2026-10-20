// Package cache 进程内缓存实现（单实例；多实例时再引入版本号轮询，接口见 port）。
package cache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	val V
	exp time.Time
}

// TTL 带过期时间的并发安全缓存；过期条目在读取时惰性淘汰。
type TTL[K comparable, V any] struct {
	mu  sync.RWMutex
	m   map[K]entry[V]
	ttl time.Duration
	now func() time.Time
}

func NewTTL[K comparable, V any](ttl time.Duration) *TTL[K, V] {
	return &TTL[K, V]{m: map[K]entry[V]{}, ttl: ttl, now: time.Now}
}

func (c *TTL[K, V]) Get(k K) (V, bool) {
	c.mu.RLock()
	e, ok := c.m[k]
	c.mu.RUnlock()
	if !ok || !c.now().Before(e.exp) {
		var zero V
		if ok {
			c.Delete(k)
		}
		return zero, false
	}
	return e.val, true
}

func (c *TTL[K, V]) Set(k K, v V) {
	c.mu.Lock()
	c.m[k] = entry[V]{val: v, exp: c.now().Add(c.ttl)}
	c.mu.Unlock()
}

func (c *TTL[K, V]) Delete(k K) {
	c.mu.Lock()
	delete(c.m, k)
	c.mu.Unlock()
}

// DeleteIf 删除满足条件的全部条目。
func (c *TTL[K, V]) DeleteIf(pred func(K) bool) {
	c.mu.Lock()
	for k := range c.m {
		if pred(k) {
			delete(c.m, k)
		}
	}
	c.mu.Unlock()
}

func (c *TTL[K, V]) Clear() {
	c.mu.Lock()
	c.m = map[K]entry[V]{}
	c.mu.Unlock()
}
