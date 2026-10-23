-- 版本不可变改由应用层保证（仓储层不提供修改版本内容的方法，保存即新增），不再使用数据库触发器
DROP TRIGGER IF EXISTS trg_scene_version_immutable ON scene_version;
DROP FUNCTION IF EXISTS scene_version_immutable();
