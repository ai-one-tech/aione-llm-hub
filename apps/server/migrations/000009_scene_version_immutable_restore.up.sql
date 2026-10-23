-- 更新即新增版本：恢复版本不可变保护（与 000004 一致）
CREATE OR REPLACE FUNCTION scene_version_immutable() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.workspace_id <> OLD.workspace_id OR NEW.scene_id <> OLD.scene_id OR NEW.version_no <> OLD.version_no
       OR NEW.prompt_template <> OLD.prompt_template OR NEW.variable_defs <> OLD.variable_defs
       OR NEW.params <> OLD.params OR NEW.model_id <> OLD.model_id
       OR NEW.fallback_model_id IS DISTINCT FROM OLD.fallback_model_id
       OR NEW.timeout_ms <> OLD.timeout_ms OR NEW.retry_times <> OLD.retry_times THEN
        RAISE EXCEPTION 'scene_version 内容不可修改';
    END IF;
    RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_scene_version_immutable ON scene_version;
CREATE TRIGGER trg_scene_version_immutable BEFORE UPDATE ON scene_version
    FOR EACH ROW EXECUTE FUNCTION scene_version_immutable();
