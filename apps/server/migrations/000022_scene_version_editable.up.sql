-- 版本允许原地修改配置：仅保护归属与版本号不变
CREATE OR REPLACE FUNCTION scene_version_immutable() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.workspace_id <> OLD.workspace_id OR NEW.scene_id <> OLD.scene_id OR NEW.version_no <> OLD.version_no THEN
        RAISE EXCEPTION 'scene_version 归属与版本号不可修改';
    END IF;
    RETURN NEW;
END $$;
