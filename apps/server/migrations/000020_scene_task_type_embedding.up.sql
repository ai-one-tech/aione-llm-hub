-- 场景类型：chat（推理）/ embedding（嵌入）；创建后不允许修改
ALTER TABLE scene DROP CONSTRAINT IF EXISTS scene_task_type_check;
ALTER TABLE scene ADD CONSTRAINT scene_task_type_check CHECK (task_type IN ('chat', 'embedding'));
