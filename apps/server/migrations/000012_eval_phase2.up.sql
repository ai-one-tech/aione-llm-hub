-- 二期评测：在一期预留表上追加列与索引（评测表一期无业务数据，均为增量变更）
ALTER TABLE eval_task
    ADD COLUMN scene_id     BIGINT REFERENCES scene (id),
    ADD COLUMN locked_by    TEXT,                 -- 持有租约的实例 ID
    ADD COLUMN heartbeat_at TIMESTAMPTZ,          -- 租约心跳，过期则可被其他实例接管
    ADD COLUMN started_at   TIMESTAMPTZ,
    ADD COLUMN finished_at  TIMESTAMPTZ;
CREATE INDEX idx_eval_task_sched ON eval_task (status, heartbeat_at) WHERE deleted_at IS NULL AND status = 'running';
CREATE INDEX idx_eval_task_ws ON eval_task (workspace_id, id DESC) WHERE deleted_at IS NULL;

ALTER TABLE eval_candidate
    ADD COLUMN name                 TEXT   NOT NULL DEFAULT '',
    ADD COLUMN sort_no              INT    NOT NULL DEFAULT 0,
    ADD COLUMN published_version_id BIGINT REFERENCES scene_version (id);
CREATE INDEX idx_eval_candidate_task ON eval_candidate (task_id) WHERE deleted_at IS NULL;

ALTER TABLE eval_run_result
    ADD COLUMN auto_score               NUMERIC(6, 3),
    ADD COLUMN manual_score             NUMERIC(6, 3),
    ADD COLUMN manual_by                TEXT,
    ADD COLUMN manual_at                TIMESTAMPTZ,
    ADD COLUMN manual_note              TEXT    NOT NULL DEFAULT '',
    ADD COLUMN format_ok                BOOLEAN,           -- 未启用格式类规则时为空
    ADD COLUMN reused_log_id            BIGINT,            -- 复用自调用日志（无外键，日志会被清理）
    ADD COLUMN judge_prompt_tokens      INT     NOT NULL DEFAULT 0,
    ADD COLUMN judge_completion_tokens  INT     NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX uk_eval_run_unit ON eval_run_result (task_id, candidate_id, item_id);
CREATE INDEX idx_eval_dataset_item_ds ON eval_dataset_item (dataset_id, id) WHERE deleted_at IS NULL;
