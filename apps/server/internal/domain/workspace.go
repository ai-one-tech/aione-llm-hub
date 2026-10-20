// Package domain 存放领域实体与规则，不依赖任何框架。
package domain

import "time"

// Workspace 是数据隔离的最小单元。
type Workspace struct {
	ID        int64
	Code      string
	Name      string
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}
