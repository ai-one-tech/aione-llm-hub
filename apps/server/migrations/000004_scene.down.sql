ALTER TABLE scene DROP CONSTRAINT IF EXISTS fk_scene_active_version;
DROP TABLE IF EXISTS scene_version;
DROP FUNCTION IF EXISTS scene_version_immutable();
DROP TABLE IF EXISTS scene;
