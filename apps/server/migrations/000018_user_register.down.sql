DROP TABLE IF EXISTS email_verification_code;
DROP INDEX IF EXISTS uk_admin_user_email;
ALTER TABLE admin_user DROP COLUMN IF EXISTS email;
