package http

import (
	"net/http"
	"sync/atomic"
)

// Switchable 可在运行期原子替换的 http.Handler：安装向导完成后由安装路由切换为完整路由。
// 在途请求在其开始时取到的 handler 上自然结束，不会看到半切换状态。
type Switchable struct{ h atomic.Pointer[http.Handler] }

func NewSwitchable() *Switchable { return &Switchable{} }

// Set 原子替换当前 handler。
func (s *Switchable) Set(h http.Handler) { s.h.Store(&h) }

func (s *Switchable) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := s.h.Load()
	if p == nil {
		http.Error(w, "service starting", http.StatusServiceUnavailable)
		return
	}
	(*p).ServeHTTP(w, r)
}
