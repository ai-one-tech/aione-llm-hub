package domain

import "errors"

// 领域级哨兵错误，由 repository 映射底层数据库错误后返回，用例层转换为应用错误。
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)
