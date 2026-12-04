package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 场景类型：创建后不可修改。
const (
	SceneTaskChat      = "chat"      // 推理场景：提示词模板 + 变量 + 调用参数
	SceneTaskEmbedding = "embedding" // 嵌入场景：仅模型、降级、超时、重试（请求体由调用方透传）
)

// ValidSceneTask 是否为受支持的场景类型。
func ValidSceneTask(t string) bool { return t == SceneTaskChat || t == SceneTaskEmbedding }

const (
	VersionActive   = "active"
	VersionArchived = "archived"
)

// PromptMessage 提示词模板中的一条消息，content 可含 {{var}} 占位符。
type PromptMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// VariableDef 变量定义。
type VariableDef struct {
	Name        string  `json:"name"`
	Required    bool    `json:"required"`
	Default     *string `json:"default,omitempty"`
	Description string  `json:"description,omitempty"`
}

// Scene 一类 LLM 调用的配置载体。
type Scene struct {
	ID                    int64
	WorkspaceID           int64
	Code                  string
	Name                  string
	Description           string
	TaskType              string // chat / embedding，创建后不可修改
	Status                string
	ActiveVersionID       *int64
	ActiveVersionNo       *int32 // 仅列表查询填充
	ActiveModelID         *int64 // 仅列表查询填充：生效版本的模型
	ActiveFallbackModelID *int64 // 仅列表查询填充：生效版本的降级模型
	ActivatedBy           string
	ActivatedAt           *time.Time
	CreatedBy             string
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// SceneVersion Scene 的配置版本；"新增"生成新版本，"修改"原地覆盖该版本。
type SceneVersion struct {
	ID              int64
	WorkspaceID     int64
	SceneID         int64
	VersionNo       int32
	Messages        []PromptMessage
	Variables       []VariableDef
	Params          map[string]any
	ModelID         int64
	FallbackModelID *int64
	TimeoutMS       int32
	RetryTimes      int32
	Status          string
	Remark          string
	CreatedBy       string
	CreatedAt       time.Time
}

// SceneActivation 一次生效版本切换事件（激活 / 回退到历史版本均记录一条，只增不改）。
type SceneActivation struct {
	ID            int64
	SceneID       int64
	FromVersionID *int64 // 首次激活时为空
	ToVersionID   int64
	Operator      string
	CreatedAt     time.Time
}

// MergeParams 合并模型默认参数与场景版本参数：按顶层 key，场景版本优先。
func MergeParams(modelDefaults, sceneParams map[string]any) map[string]any {
	if len(modelDefaults) == 0 {
		return sceneParams
	}
	out := make(map[string]any, len(modelDefaults)+len(sceneParams))
	for k, v := range modelDefaults {
		out[k] = v
	}
	for k, v := range sceneParams {
		out[k] = v
	}
	return out
}

// ResolvedModel 模型及其所属供应商（网关调用所需）。
type ResolvedModel struct {
	Model    Model
	Provider Provider
}

// SceneDisplayDesc 对外展示的场景说明：名称与描述合并为「名称 - 描述」；描述为空时只返回名称。
func SceneDisplayDesc(name, description string) string {
	name, description = strings.TrimSpace(name), strings.TrimSpace(description)
	switch {
	case description == "":
		return name
	case name == "":
		return description
	}
	return name + " - " + description
}

// SceneInfo 对外展示的场景信息：描述与当前生效版本的变量定义。
type SceneInfo struct {
	Code        string
	TaskType    string
	Description string
	Variables   []VariableDef
}

// SceneRuntime 网关运行时视图：生效版本及解析后的模型。
type SceneRuntime struct {
	Scene    Scene
	Version  SceneVersion
	Primary  ResolvedModel
	Fallback *ResolvedModel
}

// ParseSceneRef 解析调用方 model 字段：`<sceneCode>` 取生效版本（versionNo=0），`<sceneCode>@v<N>` 指定版本号 N。
// sceneCode 不含 '@'，故以最后一个 '@' 分隔；'@' 之后不是 v+正整数时返回错误。
func ParseSceneRef(model string) (code string, versionNo int32, err error) {
	i := strings.LastIndex(model, "@")
	if i < 0 {
		return model, 0, nil
	}
	code, suffix := model[:i], model[i+1:]
	n, perr := strconv.ParseInt(strings.TrimPrefix(suffix, "v"), 10, 32)
	if code == "" || strings.Contains(code, "@") || !strings.HasPrefix(suffix, "v") || perr != nil || n <= 0 {
		return "", 0, fmt.Errorf("model %q 格式不正确，应为 <sceneCode> 或 <sceneCode>@v<版本号>", model)
	}
	return code, int32(n), nil
}

// SceneRef 拼出 model 字段：versionNo 为 0 时即 sceneCode，否则 sceneCode@v<N>。
func SceneRef(code string, versionNo int32) string {
	if versionNo <= 0 {
		return code
	}
	return fmt.Sprintf("%s@v%d", code, versionNo)
}
