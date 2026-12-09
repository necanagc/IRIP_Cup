DROP TABLE IF EXISTS teacher_comments;
DROP TABLE IF EXISTS check_reports;
DROP TABLE IF EXISTS submissions;
DROP TABLE IF EXISTS topics;
DROP TABLE IF EXISTS gost_profiles;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS set_updated_at();

DROP TYPE IF EXISTS ai_confidence;
DROP TYPE IF EXISTS ai_band;
DROP TYPE IF EXISTS ml_status;
DROP TYPE IF EXISTS gost_status;
DROP TYPE IF EXISTS submission_status;
DROP TYPE IF EXISTS file_format;
DROP TYPE IF EXISTS user_role;
