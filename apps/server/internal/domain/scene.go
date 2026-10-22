package domain

import (
	"strings"
	"time"
)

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
	ID              int64
	WorkspaceID     int64
	Code            string
	Name            string
	Description     string
	Status          string
	ActiveVersionID *int64
	ActivatedBy     string
	ActivatedAt     *time.Time
	CreatedBy       string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// SceneVersion Scene 的不可变配置快照；修改即新增一条版本。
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
