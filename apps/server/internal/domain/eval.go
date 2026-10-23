package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// 评测任务状态。
const (
	TaskPending   = "pending"
	TaskRunning   = "running"
	TaskCompleted = "completed"
	TaskFailed    = "failed"
	TaskCancelled = "cancelled"
)

// 候选类型。
const (
	CandidateBaseline  = "baseline"
	CandidateCandidate = "candidate"
)

// 规则类型。
const (
	RuleJSONValid        = "json_valid"
	RuleRequiredFields   = "required_fields"
	RuleRegex            = "regex"
	RuleEqualsExpected   = "equals_expected"
	RuleContainsExpected = "contains_expected"
)

// 回放结果状态。
const (
	ResultSuccess = "success"
	ResultFailed  = "failed"
)

var taskTransitions = map[string][]string{
	TaskPending: {TaskRunning, TaskCancelled},
	TaskRunning: {TaskCompleted, TaskFailed, TaskCancelled},
}

// CanTransition 任务状态流转是否合法；终态不可再流转。
func CanTransition(from, to string) bool {
	for _, t := range taskTransitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// IsTerminal 任务是否处于终态。
func IsTerminal(status string) bool {
	return status == TaskCompleted || status == TaskFailed || status == TaskCancelled
}

// InputHash 输入变量的规范化哈希：json.Marshal 对 map 按键排序，因此与键序无关。
func InputHash(vars map[string]any) string {
	b, _ := json.Marshal(vars)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// EvalDataset 评测集。
type EvalDataset struct {
	ID          int64
	WorkspaceID int64
	SceneID     int64
	SceneCode   string
	Name        string
	Description string
	ItemCount   int64
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// EvalItem 评测集条目：输入变量快照，不依赖日志本体。
type EvalItem struct {
	ID             int64
	WorkspaceID    int64
	DatasetID      int64
	Input          map[string]any
	ExpectedOutput any // 可空
	Tags           []string
	InputHash      string
	SourceLogID    *int64
	CreatedBy      string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CandidateConfig 候选/基线的完整配置快照；回放只读快照，不依赖 Scene 版本后续变化。
type CandidateConfig struct {
	Messages        []PromptMessage `json:"messages"`
	Variables       []VariableDef   `json:"variables"`
	Params          map[string]any  `json:"params"`
	ModelID         int64           `json:"model_id"`
	FallbackModelID *int64          `json:"fallback_model_id,omitempty"`
	TimeoutMS       int32           `json:"timeout_ms"`
	RetryTimes      int32           `json:"retry_times"`
}

// FromVersion 由 Scene 版本展开出配置快照。
func FromVersion(v *SceneVersion) CandidateConfig {
	return CandidateConfig{
		Messages: v.Messages, Variables: v.Variables, Params: v.Params, ModelID: v.ModelID,
		FallbackModelID: v.FallbackModelID, TimeoutMS: v.TimeoutMS, RetryTimes: v.RetryTimes,
	}
}

// RuleSpec 一条规则校验。
type RuleSpec struct {
	Type    string   `json:"type"`
	Fields  []string `json:"fields,omitempty"`  // required_fields：输出 JSON 的必需顶层字段
	Pattern string   `json:"pattern,omitempty"` // regex
}

// JudgeSpec LLM 评审配置。
type JudgeSpec struct {
	ModelID int64   `json:"model_id"`
	Prompt  string  `json:"prompt"` // 占位符 {{input}} {{output}} {{expected}}
	Weight  float64 `json:"weight"`
}

// TaskConfig 评测任务配置（eval_task.config）。
type TaskConfig struct {
	Concurrency int        `json:"concurrency"`
	PassScore   float64    `json:"pass_score"` // 通过阈值，默认 60
	Rules       []RuleSpec `json:"rules,omitempty"`
	RuleWeight  float64    `json:"rule_weight,omitempty"`
	Judge       *JudgeSpec `json:"judge,omitempty"`
}

// EvalTask 评测任务。
type EvalTask struct {
	ID          int64
	WorkspaceID int64
	DatasetID   int64
	SceneID     int64
	Name        string
	Status      string
	TotalCount  int32
	DoneCount   int32
	Config      TaskConfig
	ErrorMsg    string
	StartedAt   *time.Time
	FinishedAt  *time.Time
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// EvalCandidate 基线或候选。
type EvalCandidate struct {
	ID                 int64
	WorkspaceID        int64
	TaskID             int64
	Kind               string
	Name               string
	SortNo             int32
	SceneVersionID     *int64
	Config             CandidateConfig
	PublishedVersionID *int64
}

// ScoreDetail 评分详情（eval_run_result.score_detail）。
type ScoreDetail struct {
	Rules  []RuleOutcome `json:"rules,omitempty"`
	Rule   *float64      `json:"rule_score,omitempty"`
	Judge  *float64      `json:"judge_score,omitempty"`
	Reason string        `json:"judge_reason,omitempty"`
	Note   string        `json:"note,omitempty"` // 降级/失败说明
}

// RuleOutcome 单条规则结果。
type RuleOutcome struct {
	Type    string `json:"type"`
	Passed  bool   `json:"passed"`
	Skipped bool   `json:"skipped,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// EvalResult 一条回放结果（配置 × 条目）。
type EvalResult struct {
	ID               int64
	WorkspaceID      int64
	TaskID           int64
	CandidateID      int64
	ItemID           int64
	Output           string
	Score            *float64 // 有效分 = 人工分优先
	AutoScore        *float64
	ManualScore      *float64
	ManualBy         string
	ManualAt         *time.Time
	ManualNote       string
	Detail           ScoreDetail
	FormatOK         *bool
	ReusedLogID      *int64
	PromptTokens     int32
	CompletionTokens int32
	JudgePromptTok   int32
	JudgeCompleteTok int32
	LatencyMS        int64
	Status           string
	ErrorMsg         string
	CreatedBy        string
	CreatedAt        time.Time
}

// CandidateStat 单个配置的汇总指标。
type CandidateStat struct {
	CandidateID      int64
	Total            int64
	Success          int64
	Failed           int64
	AvgScore         *float64
	Passed           int64
	FormatKnown      int64
	FormatOK         int64
	AvgLatencyMS     float64
	P95LatencyMS     float64
	PromptTokens     int64
	CompletionTokens int64
	JudgeTokens      int64
}
