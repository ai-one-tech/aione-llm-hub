-- 版本内容允许原地修改（调试提示词场景）；每次修改由应用层把 version_no 自动递增
DROP TRIGGER IF EXISTS trg_scene_version_immutable ON scene_version;
DROP FUNCTION IF EXISTS scene_version_immutable();
