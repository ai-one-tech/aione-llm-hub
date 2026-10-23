package port

// DBProbeResult 对目标数据库的只读检测结果，仅陈述事实，是否通过由用例判定。
type DBProbeResult struct {
	Connected        bool  // 连接并认证成功
	ConnectErr       error // Connected=false 时的原因（未脱敏，调用方负责脱敏）
	DatabaseMissing  bool  // 认证可达但目标数据库不存在（SQLSTATE 3D000）
	ServerVersionNum int
	IsSuperuser      bool
	BypassRLS        bool
	CanCreate        bool // 当前账号在当前模式下是否有 CREATE 权限
	AdminTableExists bool
	AdminCount       int64
	MigrationTable   bool  // 是否存在 schema_migrations
	MigrationVersion int64 // 当前迁移版本（无记录为 0）
	MigrationDirty   bool
}
