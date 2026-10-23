-- name: ListEvalDatasets :many
SELECT d.*, COALESCE(s.scene_code, '')::text AS scene_code,
       (SELECT count(*) FROM eval_dataset_item i WHERE i.dataset_id = d.id AND i.deleted_at IS NULL)::bigint AS item_count
FROM eval_dataset d
LEFT JOIN scene s ON s.id = d.scene_id
WHERE d.workspace_id = @workspace_id AND d.deleted_at IS NULL
  AND (sqlc.narg('scene_id')::bigint IS NULL OR d.scene_id = sqlc.narg('scene_id')::bigint)
ORDER BY d.id DESC;

-- name: GetEvalDataset :one
SELECT d.*, COALESCE(s.scene_code, '')::text AS scene_code,
       (SELECT count(*) FROM eval_dataset_item i WHERE i.dataset_id = d.id AND i.deleted_at IS NULL)::bigint AS item_count
FROM eval_dataset d
LEFT JOIN scene s ON s.id = d.scene_id
WHERE d.workspace_id = $1 AND d.id = $2 AND d.deleted_at IS NULL;

-- name: CreateEvalDataset :one
INSERT INTO eval_dataset (workspace_id, scene_id, name, description, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: UpdateEvalDataset :execrows
UPDATE eval_dataset SET name = $3, description = $4, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: DeleteEvalDataset :execrows
UPDATE eval_dataset SET deleted_at = now(), updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CountEvalItems :one
SELECT count(*) FROM eval_dataset_item WHERE workspace_id = $1 AND dataset_id = $2 AND deleted_at IS NULL;

-- name: ListEvalItems :many
SELECT * FROM eval_dataset_item
WHERE workspace_id = @workspace_id AND dataset_id = @dataset_id AND deleted_at IS NULL
ORDER BY id
LIMIT @lim OFFSET @off;

-- name: ListEvalItemsAll :many
SELECT * FROM eval_dataset_item
WHERE workspace_id = $1 AND dataset_id = $2 AND deleted_at IS NULL
ORDER BY id
LIMIT $3;

-- name: GetEvalItem :one
SELECT * FROM eval_dataset_item WHERE workspace_id = $1 AND dataset_id = $2 AND id = $3 AND deleted_at IS NULL;

-- name: GetEvalItemsByIDs :many
-- 对比报告使用：含已删除条目（结果仍引用）
SELECT * FROM eval_dataset_item WHERE workspace_id = $1 AND id = ANY(@ids::bigint[]);

-- name: InsertEvalItem :execrows
INSERT INTO eval_dataset_item (workspace_id, dataset_id, input, expected_output, tags, input_hash, source_log_id, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (dataset_id, input_hash) WHERE deleted_at IS NULL DO NOTHING;

-- name: UpdateEvalItem :execrows
UPDATE eval_dataset_item
SET input = $4, expected_output = $5, tags = $6, input_hash = $7, updated_at = now()
WHERE workspace_id = $1 AND dataset_id = $2 AND id = $3 AND deleted_at IS NULL;

-- name: DeleteEvalItem :execrows
UPDATE eval_dataset_item SET deleted_at = now(), updated_at = now()
WHERE workspace_id = $1 AND dataset_id = $2 AND id = $3 AND deleted_at IS NULL;

-- name: CountEvalTasksByDataset :one
SELECT count(*) FROM eval_task
WHERE workspace_id = $1 AND dataset_id = $2 AND deleted_at IS NULL AND status IN ('pending', 'running');
