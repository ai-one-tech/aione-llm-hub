-- name: CreateEvalTask :one
INSERT INTO eval_task (workspace_id, dataset_id, scene_id, name, total_count, config, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetEvalTask :one
SELECT * FROM eval_task WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: ListEvalTasks :many
SELECT t.*, COALESCE(d.name, '')::text AS dataset_name, COALESCE(s.scene_code, '')::text AS scene_code
FROM eval_task t
LEFT JOIN eval_dataset d ON d.id = t.dataset_id
LEFT JOIN scene s ON s.id = t.scene_id
WHERE t.workspace_id = @workspace_id AND t.deleted_at IS NULL
  AND (sqlc.narg('dataset_id')::bigint IS NULL OR t.dataset_id = sqlc.narg('dataset_id')::bigint)
ORDER BY t.id DESC
LIMIT @lim OFFSET @off;

-- name: CountEvalTasks :one
SELECT count(*) FROM eval_task
WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg('dataset_id')::bigint IS NULL OR dataset_id = sqlc.narg('dataset_id')::bigint);

-- name: CreateEvalCandidate :one
INSERT INTO eval_candidate (workspace_id, task_id, kind, name, sort_no, scene_version_id, config, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListEvalCandidates :many
SELECT * FROM eval_candidate WHERE workspace_id = $1 AND task_id = $2 AND deleted_at IS NULL ORDER BY sort_no, id;

-- name: GetEvalCandidate :one
SELECT * FROM eval_candidate WHERE workspace_id = $1 AND task_id = $2 AND id = $3 AND deleted_at IS NULL;

-- name: SetEvalCandidatePublished :execrows
UPDATE eval_candidate SET published_version_id = $4, updated_at = now()
WHERE workspace_id = $1 AND task_id = $2 AND id = $3 AND deleted_at IS NULL;

-- name: StartEvalTask :execrows
UPDATE eval_task
SET status = 'running', started_at = now(), locked_by = NULL, heartbeat_at = NULL, error_msg = '', updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL AND status = 'pending';

-- name: CancelEvalTask :execrows
UPDATE eval_task
SET status = 'cancelled', finished_at = now(), locked_by = NULL, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL AND status IN ('pending', 'running');

-- name: ClaimEvalTasks :many
-- 调度器（RLS 绕过）抢占无人持有或心跳过期的运行中任务
UPDATE eval_task SET locked_by = @instance::text, heartbeat_at = now(), updated_at = now()
WHERE id IN (
    SELECT t.id FROM eval_task t
    WHERE t.status = 'running' AND t.deleted_at IS NULL
      AND (t.heartbeat_at IS NULL OR t.heartbeat_at < now() - make_interval(secs => @stale_secs::int))
    ORDER BY t.id
    LIMIT @lim
    FOR UPDATE SKIP LOCKED
)
RETURNING *;

-- name: HeartbeatEvalTask :one
-- 刷新租约并返回当前状态；租约已丢失（被他人接管）时无行
UPDATE eval_task SET heartbeat_at = now()
WHERE workspace_id = $1 AND id = $2 AND locked_by = $3 AND deleted_at IS NULL
RETURNING status;

-- name: SyncEvalProgress :one
UPDATE eval_task
SET done_count = (SELECT count(*) FROM eval_run_result r WHERE r.task_id = @id::bigint), updated_at = now()
WHERE eval_task.workspace_id = @workspace_id AND eval_task.id = @id::bigint
RETURNING done_count;

-- name: FinishEvalTask :execrows
UPDATE eval_task
SET status = @status::text, error_msg = @error_msg::text, finished_at = now(), locked_by = NULL, updated_at = now(),
    done_count = (SELECT count(*) FROM eval_run_result r WHERE r.task_id = @id::bigint)
WHERE eval_task.workspace_id = @workspace_id AND eval_task.id = @id::bigint AND eval_task.locked_by = @locked_by::text AND eval_task.status = 'running';

-- name: DeleteEvalResultsByTask :exec
DELETE FROM eval_run_result WHERE workspace_id = $1 AND task_id = $2;

-- name: SoftDeleteEvalTask :execrows
UPDATE eval_task SET deleted_at = now(), updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: SoftDeleteEvalCandidates :exec
UPDATE eval_candidate SET deleted_at = now(), updated_at = now() WHERE workspace_id = $1 AND task_id = $2 AND deleted_at IS NULL;

-- name: CountEvalCandidatesByVersion :one
-- 版本引用保护：被评测候选/基线引用
SELECT count(*) FROM eval_candidate WHERE workspace_id = $1 AND scene_version_id = $2 AND deleted_at IS NULL;

-- name: LockRunningEvalTask :one
-- 写结果前共享锁住运行中的任务：与取消/删除互斥，保证取消或删除之后不再落结果
SELECT id FROM eval_task
WHERE workspace_id = $1 AND id = $2 AND status = 'running' AND deleted_at IS NULL
FOR SHARE;
