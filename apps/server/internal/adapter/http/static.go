package http

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// serveWeb 在 dir 非空且存在时托管前端静态资源，并对未知的前端路由回退到 index.html（SPA）。
// /api、/v1、/swagger 下未命中的路径仍返回 404，不被回退吞掉。
func serveWeb(r *gin.Engine, dir string) {
	if dir == "" {
		return
	}
	index := filepath.Join(dir, "index.html")
	if _, err := os.Stat(index); err != nil {
		return
	}
	root := filepath.Clean(dir)
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Status(http.StatusNotFound)
			return
		}
		for _, prefix := range []string{"/api/", "/v1/", "/swagger/"} {
			if strings.HasPrefix(p, prefix) {
				c.Status(http.StatusNotFound)
				return
			}
		}
		// 路径穿越防护：清理后必须仍位于 root 之下
		full := filepath.Join(root, filepath.Clean("/"+p))
		if rel, err := filepath.Rel(root, full); err == nil && !strings.HasPrefix(rel, "..") {
			if st, err := os.Stat(full); err == nil && !st.IsDir() {
				// 带哈希的构建产物可长期缓存；其余（含 index.html）不缓存
				if strings.HasPrefix(p, "/assets/") {
					c.Header("Cache-Control", "public, max-age=31536000, immutable")
				}
				c.File(full)
				return
			}
		}
		c.Header("Cache-Control", "no-cache")
		c.File(index)
	})
}
