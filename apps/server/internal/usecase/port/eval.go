package port

import (
	"context"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// EvalDatasetRepository 评测集与条目存储端口；工作空间取自 ctx（reqctx）。
type EvalDatasetRepository interface {
	List(ctx context.Context, sceneID *int64) ([]domain.EvalDataset, error)
	Get(ctx context.Context, id int64) (*domain.EvalDataset, error)
	Create(ctx context.Context, d *domain.EvalDataset) (*domain.EvalDataset, error)
	Update(ctx context.Context, id int64, name, description string) error
	Delete(ctx context.Context, id int64) error
	// CountActiveTasks 引用该评测集且未结束的任务数。
	CountActiveTasks(ctx context.Context, id int64) (int64, error)

	CountItems(ctx context.Context, datasetID int64) (int64, error)
	ListItems(ctx context.Context, datasetID int64, page, size int) ([]domain.EvalItem, int64, error)
	ListAllItems(ctx context.Context, datasetID int64, limit int) ([]domain.EvalItem, error)
	GetItem(ctx context.Context, datasetID, itemID int64) (*domain.EvalItem, error)
	GetItemsByIDs(ctx context.Context, ids []int64) ([]domain.EvalItem, error)
	// AddItems 同一事务内批量写入，重复输入跳过，返回新增条数。
	AddItems(ctx context.Context, datasetID int64, items []domain.EvalItem) (int, error)
	// UpdateItem 修改输入/期望输出/标签；与同集内其他条目输入重复返回 domain.ErrConflict。
	UpdateItem(ctx context.Context, datasetID int64, it *domain.EvalItem) error
	DeleteItem(ctx context.Context, datasetID, itemID int64) error
}

// EvalTaskListItem 任务列表项。
type EvalTaskListItem struct {
	domain.EvalTask
	DatasetName string
	SceneCode   string
}

// EvalTaskRepository 评测任务存储端口；工作空间取自 ctx。
type EvalTaskRepository interface {
	// Create 同一事务写入任务与全部候选（含基线）。
	Create(ctx context.Context, t *domain.EvalTask, cands []domain.EvalCandidate) (*domain.EvalTask, []domain.EvalCandidate, error)
	Get(ctx context.Context, id int64) (*domain.EvalTask, error)
	List(ctx context.Context, datasetID *int64, page, size int) ([]EvalTaskListItem, int64, error)
	Candidates(ctx context.Context, taskID int64) ([]domain.EvalCandidate, error)
	Candidate(ctx context.Context, taskID, id int64) (*domain.EvalCandidate, error)
	// Start pending→running；状态不符返回 false。
	Start(ctx context.Context, id int64) (bool, error)
	// Cancel pending/running→cancelled；状态不符返回 false。
	Cancel(ctx context.Context, id int64) (bool, error)
	// Delete 物理删除回放结果，并逻辑删除任务与候选。
	Delete(ctx context.Context, id int64) error
	SetCandidatePublished(ctx context.Context, taskID, candidateID, versionID int64) error
	// VersionReferenced Scene 版本是否被评测候选/基线引用。
	VersionReferenced(ctx context.Context, versionID int64) (bool, error)
}

// EvalLeaseRepository 调度器使用的租约端口。Claim 跨工作空间（RLS 绕过），其余方法工作空间取自 ctx。
type EvalLeaseRepository interface {
	Claim(ctx context.Context, instance string, staleSecs, limit int) ([]domain.EvalTask, error)
	// Heartbeat 刷新心跳并返回任务当前状态；租约已丢失返回 ok=false。
	Heartbeat(ctx context.Context, taskID int64, instance string) (status string, ok bool, err error)
	SyncProgress(ctx context.Context, taskID int64) (int32, error)
	// Finish running→终态；租约丢失或状态已变返回 false。
	Finish(ctx context.Context, taskID int64, instance, status, errMsg string) (bool, error)
}

// EvalResultRepository 回放结果存储端口；工作空间取自 ctx。
type EvalResultRepository interface {
	// Insert 幂等写入，已存在返回 false。
	Insert(ctx context.Context, r *domain.EvalResult) (bool, error)
	DoneUnits(ctx context.Context, taskID int64) (map[[2]int64]bool, error) // key = {candidateID, itemID}
	Get(ctx context.Context, taskID, id int64) (*domain.EvalResult, error)
	// SetManual score 为空表示撤销人工分。
	SetManual(ctx context.Context, taskID, id int64, score *float64, by, note string) (*domain.EvalResult, error)
	Aggregate(ctx context.Context, taskID int64, passScore float64) ([]domain.CandidateStat, error)
	// CompareItems 返回参与对比的条目 ID（分页）与总数；filter: ""|failed|reviewed|worse_than_baseline。
	CompareItems(ctx context.Context, taskID int64, filter string, page, size int) ([]int64, int64, error)
	ByItems(ctx context.Context, taskID int64, itemIDs []int64) ([]domain.EvalResult, error)
}

// EvalLogFilter 从调用日志创建评测条目的筛选条件；From 含、To 不含。
type EvalLogFilter struct {
	WorkspaceID int64
	SceneID     int64
	From, To    time.Time
	VersionID   *int64
	ModelID     *int64
	Status      string
	APIKeyID    *int64
	TraceID     string
	BizID       string
}

// LogInput 日志的输入变量。
type LogInput struct {
	ID        int64
	SceneID   int64
	Source    string // 日志来源；playground 不得进入评测集
	Variables map[string]any
}

// LogReuse 基线复用所需的日志摘要。
type LogReuse struct {
	ID               int64
	VersionID        int64
	Status           string
	Content          string
	PromptTokens     int32
	CompletionTokens int32
	LatencyMS        int64
}

// EvalLogSource 评测对调用日志的只读访问。
type EvalLogSource interface {
	Count(ctx context.Context, f EvalLogFilter) (int64, error)
	ListInputs(ctx context.Context, f EvalLogFilter, limit int) ([]LogInput, error)
	InputsByIDs(ctx context.Context, workspaceID int64, ids []int64) ([]LogInput, error)
	ReuseInfo(ctx context.Context, workspaceID int64, ids []int64) ([]LogReuse, error)
}

// SceneVersionPublisher 评测发布为 Scene 新版本所需的能力（由 Scene 用例适配）。
type SceneVersionPublisher interface {
	Publish(ctx context.Context, sceneID int64, cfg domain.CandidateConfig, remark string) (*domain.SceneVersion, error)
	Activate(ctx context.Context, sceneID, versionID int64) error
}
