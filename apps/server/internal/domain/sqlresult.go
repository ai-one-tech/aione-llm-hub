package domain

// SQLResult SQL 控制台的执行结果。有结果集时 Columns/Rows 非空；
// 无结果集的语句（INSERT/UPDATE/DDL 等）仅返回 CommandTag 与影响行数。
type SQLResult struct {
	Columns    []string
	Rows       [][]*string // nil 元素表示 SQL NULL
	Truncated  bool        // 结果行数超过上限被截断
	CommandTag string
	Affected   int64
	ElapsedMS  int64
}
