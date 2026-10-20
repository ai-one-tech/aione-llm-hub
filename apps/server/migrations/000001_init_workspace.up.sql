CREATE TABLE workspace (
    id          BIGSERIAL PRIMARY KEY,
    code        TEXT        NOT NULL,
    name        TEXT        NOT NULL,
    created_by  TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ
);

-- 逻辑删除：仅未删除的记录要求 code 唯一
CREATE UNIQUE INDEX uk_workspace_code ON workspace (code) WHERE deleted_at IS NULL;
