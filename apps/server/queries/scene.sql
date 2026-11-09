-- name: ListScenes :many
-- 列表附带生效版本号与模型
SELECT sqlc.embed(s), v.version_no AS active_version_no, v.model_id AS active_model_id, v.fallback_model_id AS active_fallback_model_id
FROM scene s
LEFT JOIN scene_version v ON v.id = s.active_version_id AND v.scene_id = s.id
WHERE s.workspace_id = $1 AND s.deleted_at IS NULL
ORDER BY s.id;

-- name: GetScene :one
SELECT * FROM scene WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: GetSceneByCode :one
SELECT * FROM scene WHERE workspace_id = $1 AND scene_code = $2 AND deleted_at IS NULL;

-- name: CreateScene :one
INSERT INTO scene (workspace_id, scene_code, name, description, task_type, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateScene :one
UPDATE scene SET name = $3, description = $4, scene_code = $5, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: DeleteScene :execrows
UPDATE scene SET deleted_at = now(), updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: LockScene :one
SELECT id FROM scene WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE;

-- name: NextVersionNo :one
SELECT (COALESCE(MAX(version_no), 0) + 1)::int FROM scene_version WHERE scene_id = $1;

-- name: CreateSceneVersion :one
INSERT INTO scene_version (workspace_id, scene_id, version_no, prompt_template, variable_defs, params,
                           model_id, fallback_model_id, timeout_ms, retry_times, remark, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: UpdateSceneVersion :one
UPDATE scene_version SET prompt_template = $4, variable_defs = $5, params = $6, model_id = $7,
       fallback_model_id = $8, timeout_ms = $9, retry_times = $10, remark = $11, updated_at = now()
WHERE workspace_id = $1 AND scene_id = $2 AND id = $3
RETURNING *;

-- name: ListSceneVersions :many
SELECT * FROM scene_version WHERE workspace_id = $1 AND scene_id = $2 ORDER BY version_no DESC;

-- name: GetSceneVersion :one
SELECT * FROM scene_version WHERE workspace_id = $1 AND scene_id = $2 AND id = $3;

-- name: GetSceneVersionByID :one
SELECT * FROM scene_version WHERE workspace_id = $1 AND id = $2;

-- name: GetSceneVersionByNo :one
-- 网关按 sceneCode@vN 指定版本号调用
SELECT * FROM scene_version WHERE workspace_id = $1 AND scene_id = $2 AND version_no = $3;

-- name: SetSceneVersionStatus :execrows
UPDATE scene_version SET status = $4, updated_at = now()
WHERE workspace_id = $1 AND scene_id = $2 AND id = $3;

-- name: ActivateSceneVersion :execrows
UPDATE scene SET active_version_id = $3, activated_by = $4, activated_at = now(), updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: IsModelReferenced :one
SELECT EXISTS (SELECT 1 FROM scene_version WHERE model_id = $1 OR fallback_model_id = $1);

-- name: GetModelAny :one
SELECT * FROM model WHERE id = $1;

-- name: GetProviderAny :one
SELECT * FROM provider WHERE id = $1;

-- name: ListActiveSceneCodes :many
SELECT scene_code FROM scene
WHERE workspace_id = $1 AND deleted_at IS NULL AND active_version_id IS NOT NULL AND status = 'active'
ORDER BY scene_code;

-- name: ListActiveSceneInfos :many
-- /v1/models 列表：生效场景及其生效版本的变量定义
SELECT s.scene_code, s.name, s.description, s.task_type, v.variable_defs
FROM scene s
JOIN scene_version v ON v.id = s.active_version_id AND v.scene_id = s.id
WHERE s.workspace_id = $1 AND s.deleted_at IS NULL AND s.active_version_id IS NOT NULL AND s.status = 'active'
ORDER BY s.scene_code;

-- name: LockSceneActive :one
SELECT active_version_id FROM scene WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE;

-- name: GetLatestSceneVersionID :one
SELECT id FROM scene_version WHERE scene_id = $1 ORDER BY version_no DESC LIMIT 1;

-- name: InsertSceneActivation :exec
INSERT INTO scene_activation (workspace_id, scene_id, from_version_id, to_version_id, operator)
VALUES ($1, $2, $3, $4, $5);

-- name: ListSceneActivations :many
SELECT * FROM scene_activation WHERE workspace_id = $1 AND scene_id = $2 ORDER BY id DESC LIMIT 200;
