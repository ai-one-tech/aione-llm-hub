-- 平台级：供应商与模型，无 workspace_id，不启用 RLS
CREATE TABLE provider (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL,
    type        TEXT        NOT NULL CHECK (type IN ('openai_compatible', 'anthropic')),
    base_url    TEXT        NOT NULL,
    credential  TEXT        NOT NULL DEFAULT '',  -- 一期明文存储，接口不回显
    status      TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_by  TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_provider_name ON provider (name) WHERE deleted_at IS NULL;

CREATE TABLE model (
    id             BIGSERIAL PRIMARY KEY,
    provider_id    BIGINT      NOT NULL REFERENCES provider (id),
    name           TEXT        NOT NULL,                      -- 展示名
    model_id       TEXT        NOT NULL,                      -- 上游模型标识
    task_type      TEXT        NOT NULL DEFAULT 'chat' CHECK (task_type IN ('chat')),
    context_length INT         NOT NULL DEFAULT 0,
    capabilities   TEXT[]      NOT NULL DEFAULT '{}',
    status         TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_by     TEXT        NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at     TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_model_provider_model ON model (provider_id, model_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_model_provider ON model (provider_id);
