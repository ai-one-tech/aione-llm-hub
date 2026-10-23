DROP INDEX IF EXISTS idx_eval_dataset_item_ds;
DROP INDEX IF EXISTS uk_eval_run_unit;
ALTER TABLE eval_run_result
    DROP COLUMN IF EXISTS judge_completion_tokens, DROP COLUMN IF EXISTS judge_prompt_tokens,
    DROP COLUMN IF EXISTS reused_log_id, DROP COLUMN IF EXISTS format_ok, DROP COLUMN IF EXISTS manual_note,
    DROP COLUMN IF EXISTS manual_at, DROP COLUMN IF EXISTS manual_by, DROP COLUMN IF EXISTS manual_score,
    DROP COLUMN IF EXISTS auto_score;
DROP INDEX IF EXISTS idx_eval_candidate_task;
ALTER TABLE eval_candidate DROP COLUMN IF EXISTS published_version_id, DROP COLUMN IF EXISTS sort_no, DROP COLUMN IF EXISTS name;
DROP INDEX IF EXISTS idx_eval_task_ws;
DROP INDEX IF EXISTS idx_eval_task_sched;
ALTER TABLE eval_task
    DROP COLUMN IF EXISTS finished_at, DROP COLUMN IF EXISTS started_at, DROP COLUMN IF EXISTS heartbeat_at,
    DROP COLUMN IF EXISTS locked_by, DROP COLUMN IF EXISTS scene_id;
