DELETE FROM scene WHERE task_type = 'embedding';
ALTER TABLE scene DROP CONSTRAINT IF EXISTS scene_task_type_check;
ALTER TABLE scene ADD CONSTRAINT scene_task_type_check CHECK (task_type IN ('chat'));
