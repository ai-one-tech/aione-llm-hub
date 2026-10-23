-- 评测相关表结构（二期功能，一期仅预留，不提供业务接口）
CREATE TABLE eval_dataset (
    id           BIGSERIAL PRIMARY KEY,
    workspace_id BIGINT      NOT NULL REFERENCES workspace (id),
    scene_id     BIGINT      NOT NULL REFERENCES scene (id),
    name         TEXT        NOT NULL,
    description  TEXT        NOT NULL DEFAULT '',
    created_by   TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_eval_dataset_name ON eval_dataset (workspace_id, name) WHERE deleted_at IS NULL;

CREATE TABLE eval_dataset_item (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    BIGINT      NOT NULL REFERENCES workspace (id),
    dataset_id      BIGINT      NOT NULL REFERENCES eval_dataset (id),
    input           JSONB       NOT NULL,              -- 输入变量快照，不依赖日志本体
    expected_output JSONB,
    tags            TEXT[]      NOT NULL DEFAULT '{}',
    input_hash      TEXT        NOT NULL,              -- 按输入去重
    source_log_id   BIGINT,                            -- 仅追溯，无外键
    created_by      TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_eval_item_hash ON eval_dataset_item (dataset_id, input_hash) WHERE deleted_at IS NULL;

CREATE TABLE eval_task (
    id           BIGSERIAL PRIMARY KEY,
    workspace_id BIGINT      NOT NULL REFERENCES workspace (id),
    dataset_id   BIGINT      NOT NULL REFERENCES eval_dataset (id),
    name         TEXT        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled')),
    total_count  INT         NOT NULL DEFAULT 0,
    done_count   INT         NOT NULL DEFAULT 0,
    config       JSONB       NOT NULL DEFAULT '{}',    -- 并发、样本上限、评分策略
    error_msg    TEXT        NOT NULL DEFAULT '',
    created_by   TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);

CREATE TABLE eval_candidate (
    id               BIGSERIAL PRIMARY KEY,
    workspace_id     BIGINT      NOT NULL REFERENCES workspace (id),
    task_id          BIGINT      NOT NULL REFERENCES eval_task (id),
    kind             TEXT        NOT NULL CHECK (kind IN ('baseline', 'candidate')),
    scene_version_id BIGINT      REFERENCES scene_version (id),
    config           JSONB       NOT NULL DEFAULT '{}',  -- 候选的供应商/模型/提示词/参数
    created_by       TEXT        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at       TIMESTAMPTZ
);

-- 回放结果：随评测任务删除而物理删除，不受日志保留期影响
CREATE TABLE eval_run_result (
    id                BIGSERIAL PRIMARY KEY,
    workspace_id      BIGINT      NOT NULL REFERENCES workspace (id),
    task_id           BIGINT      NOT NULL REFERENCES eval_task (id) ON DELETE CASCADE,
    candidate_id      BIGINT      NOT NULL REFERENCES eval_candidate (id) ON DELETE CASCADE,
    item_id           BIGINT      NOT NULL REFERENCES eval_dataset_item (id),
    output            JSONB       NOT NULL DEFAULT '{}',
    score             NUMERIC(6, 3),
    score_detail      JSONB       NOT NULL DEFAULT '{}',
    prompt_tokens     INT         NOT NULL DEFAULT 0,
    completion_tokens INT         NOT NULL DEFAULT 0,
    latency_ms        BIGINT      NOT NULL DEFAULT 0,
    status            TEXT        NOT NULL DEFAULT 'success',
    error_msg         TEXT        NOT NULL DEFAULT '',
    created_by        TEXT        NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_eval_run_task ON eval_run_result (task_id, candidate_id);

DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['eval_dataset', 'eval_dataset_item', 'eval_task', 'eval_candidate', 'eval_run_result'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY ws_isolation ON %I USING (workspace_id = app_current_workspace() OR app_rls_bypass()) WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass())', t);
    END LOOP;
END $$;
