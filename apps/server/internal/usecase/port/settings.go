package port

// SettingMode 参数的生效方式。
type SettingMode string

const (
	SettingHot      SettingMode = "hot"      // 保存后即时生效
	SettingRestart  SettingMode = "restart"  // 保存后需重启生效
	SettingReadOnly SettingMode = "readonly" // 只读展示
)

// 参数值来源。
const (
	SourceDefault = "default"
	SourceDotenv  = "dotenv"
	SourceFile    = "file"
	SourceEnv     = "env"
)

// SettingDef 参数静态描述。
type SettingDef struct {
	Key       string
	Group     string
	Label     string
	Kind      string // int / bool / enum / string / secret
	Mode      SettingMode
	Options   []string // Kind=enum 时的可选值
	Sensitive bool
}

// SettingValue 参数及其当前取值（均为原始值，脱敏由用例负责）。
type SettingValue struct {
	SettingDef
	Value   string // 已保存的有效值
	Default string
	Running string // 进程启动时的值
	Source  string
	Locked  bool // 被进程环境变量占用，不可修改
}

// SettingsStore 设置的读取、校验与持久化（覆盖文件）。
type SettingsStore interface {
	List() []SettingValue
	// Validate 对单个参数做语法校验。
	Validate(key, value string) error
	// Save 原子写入覆盖文件；成功后 List 返回新值。
	Save(changes map[string]string) error
}
