-- 审计日志：平台级，不启用 RLS；仅超级管理员接口读取，只增不改
CREATE TABLE audit_log (
    id           BIGSERIAL PRIMARY KEY,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    operator     TEXT        NOT NULL,
    operator_id  BIGINT,
    workspace_id BIGINT,
    source       TEXT        NOT NULL,
    ip           TEXT        NOT NULL DEFAULT '',
    action       TEXT        NOT NULL,
    target_type  TEXT        NOT NULL DEFAULT '',
    target_id    TEXT        NOT NULL DEFAULT '',
    target_name  TEXT        NOT NULL DEFAULT '',
    success      BOOLEAN     NOT NULL DEFAULT TRUE,
    summary      TEXT        NOT NULL,
    detail       JSONB       NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX idx_audit_log_created ON audit_log (created_at DESC, id DESC);
CREATE INDEX idx_audit_log_operator ON audit_log (operator, created_at DESC);
CREATE INDEX idx_audit_log_action ON audit_log (action, created_at DESC);
CREATE INDEX idx_audit_log_target ON audit_log (target_type, target_id);

-- 防篡改：禁止 UPDATE / DELETE；保留期限清理在事务内 SET LOCAL app.audit_purge = 'on' 放行
CREATE OR REPLACE FUNCTION audit_log_immutable() RETURNS trigger AS $$
BEGIN
    IF current_setting('app.audit_purge', true) = 'on' THEN
        -- 仅放行 DELETE；UPDATE 即使在清理模式下也必须拒绝
        IF TG_OP = 'DELETE' THEN
            RETURN OLD;
        END IF;
    END IF;
    RAISE EXCEPTION 'audit_log 只增不改';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_audit_log_immutable
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_immutable();
