// Package buildinfo 保存构建时通过 -ldflags -X 注入的版本信息。
package buildinfo

// 以下变量由链接器在构建时覆盖；未注入时（本地 go run / go build）保持默认值，版本号为 v0.0.0。
var (
	Version   = "v0.0.0"
	Commit    = "unknown"
	BuildTime = "unknown"
)
