package port

import (
	"context"
	"errors"
	"time"

	"aione-llm-hub/server/internal/domain"
)

// ErrNoPartition 写入日志时缺少对应时间的分区。
var ErrNoPartition = errors.New("call_log 缺少对应分区")

// CallLogFilter 日志检索条件；From 含、To 不含。
type CallLogFilter struct {
	WorkspaceID int64
	From, To    time.Time
	SceneCode   string
	VersionID   *int64
	ModelID     *int64
	ApiKeyID    *int64
	ClientIP    string
	Status      string
	EntryType   string
	Source      string
	TraceID     string
	BizID       string
	Page        int
	PageSize    int
}

// CallLogRepository 调用日志存储端口。
type CallLogRepository interface {
	// WriteBatch 同一事务写入日志并增量累加用量日聚合；缺分区时返回 ErrNoPartition。
	WriteBatch(ctx context.Context, events []*domain.CallEvent) error
	Search(ctx context.Context, f CallLogFilter) ([]domain.CallLogItem, int64, error)
	Get(ctx context.Context, workspaceID, id int64) (*domain.CallLogDetail, error)
}

// UsageRepository 用量查询端口。
type UsageRepository interface {
	Trend(ctx context.Context, workspaceID int64, from, to time.Time, sceneID *int64) ([]domain.UsagePoint, error)
	Rank(ctx context.Context, workspaceID int64, dim string, from, to time.Time, limit int, sort string) ([]domain.UsageRankItem, error)
}

// PartitionManager 日志分区维护。
type PartitionManager interface {
	// EnsureRange 确保覆盖 [from, to]（按 UTC 日）的分区存在。
	EnsureRange(ctx context.Context, from, to time.Time) error
	// DropExpired 删除整个分区都早于保留期的分区，返回被删除的分区名。
	DropExpired(ctx context.Context, now time.Time, retentionDays int) ([]string, error)
}
