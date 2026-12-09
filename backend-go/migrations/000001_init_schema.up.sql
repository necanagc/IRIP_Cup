CREATE TYPE user_role         AS ENUM ('student', 'teacher', 'admin');
CREATE TYPE file_format       AS ENUM ('docx');
CREATE TYPE submission_status AS ENUM ('pending', 'checked', 'evaluated');
CREATE TYPE gost_status       AS ENUM ('passed', 'warnings', 'failed');
CREATE TYPE ml_status         AS ENUM ('queued', 'done', 'failed', 'unavailable');
CREATE TYPE ai_band           AS ENUM ('low', 'review', 'high');
CREATE TYPE ai_confidence     AS ENUM ('low', 'normal');

CREATE FUNCTION set_updated_at() RETURNS trigger
    LANGUAGE plpgsql AS
$$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;

CREATE TABLE users (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    login         text        NOT NULL,
    password_hash text        NOT NULL, -- Argon2id PHC
    role          user_role   NOT NULL,
    display_name  text        NOT NULL,
    group_name    text,
    created_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT users_login_check         CHECK (login = btrim(login) AND char_length(login) BETWEEN 1 AND 128),
    CONSTRAINT users_password_hash_check CHECK (password_hash <> ''),
    CONSTRAINT users_display_name_check  CHECK (display_name = btrim(display_name) AND char_length(display_name) BETWEEN 1 AND 255),
    CONSTRAINT users_group_name_check    CHECK (group_name IS NULL OR (group_name = btrim(group_name) AND char_length(group_name) BETWEEN 1 AND 64)),
    CONSTRAINT users_group_student_check CHECK (
        (role = 'student' AND group_name IS NOT NULL)
        OR (role <> 'student' AND group_name IS NULL)
    )
);

CREATE UNIQUE INDEX users_login_lower_uk ON users (lower(login));
CREATE INDEX users_role_group_idx ON users (role, group_name);

CREATE TABLE refresh_tokens (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash text        NOT NULL, -- SHA-256 hex
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT refresh_tokens_token_hash_uk    UNIQUE (token_hash),
    CONSTRAINT refresh_tokens_token_hash_check CHECK (token_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT refresh_tokens_expiry_check     CHECK (expires_at > created_at),
    CONSTRAINT refresh_tokens_revoked_check    CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

CREATE INDEX refresh_tokens_user_active_idx ON refresh_tokens (user_id) WHERE revoked_at IS NULL;
CREATE INDEX refresh_tokens_expires_at_idx  ON refresh_tokens (expires_at);

CREATE TABLE gost_profiles (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    code       text        NOT NULL,
    name       text        NOT NULL,
    department text        NOT NULL DEFAULT '',
    yaml_rules text        NOT NULL DEFAULT '', -- обновляется из YAML при старте сервиса
    updated_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT gost_profiles_code_uk          UNIQUE (code),
    CONSTRAINT gost_profiles_code_check       CHECK (code ~ '^[a-z0-9_]{1,64}$'),
    CONSTRAINT gost_profiles_name_check       CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 255),
    CONSTRAINT gost_profiles_department_check CHECK (department = btrim(department) AND char_length(department) <= 255)
);

CREATE TRIGGER gost_profiles_set_updated_at
    BEFORE UPDATE ON gost_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE topics (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    title           text        NOT NULL,
    gost_profile_id uuid        NOT NULL REFERENCES gost_profiles (id) ON DELETE RESTRICT,
    deadline_at     timestamptz NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT topics_title_check CHECK (title = btrim(title) AND char_length(title) BETWEEN 1 AND 255)
);

CREATE INDEX topics_gost_profile_idx ON topics (gost_profile_id);

CREATE TABLE submissions (
    id           uuid              PRIMARY KEY DEFAULT gen_random_uuid(),
    student_id   uuid              NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    topic_id     uuid              NOT NULL REFERENCES topics (id) ON DELETE RESTRICT,
    file_name    text              NOT NULL,
    file_format  file_format       NOT NULL DEFAULT 'docx',
    storage_ref  text              NOT NULL,
    status       submission_status NOT NULL DEFAULT 'pending',
    upload_count integer           NOT NULL DEFAULT 1,
    uploaded_at  timestamptz(3)    NOT NULL DEFAULT now(), -- токен версии для 409 Conflict (мс совпадают с JS Date)
    created_at   timestamptz       NOT NULL DEFAULT now(),
    updated_at   timestamptz       NOT NULL DEFAULT now(),

    CONSTRAINT submissions_student_topic_uk   UNIQUE (student_id, topic_id),
    CONSTRAINT submissions_storage_ref_uk     UNIQUE (storage_ref),
    CONSTRAINT submissions_file_name_check    CHECK (file_name = btrim(file_name) AND char_length(file_name) BETWEEN 1 AND 255),
    CONSTRAINT submissions_storage_ref_check  CHECK (storage_ref ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.docx$'),
    CONSTRAINT submissions_upload_count_check CHECK (upload_count >= 1)
);

CREATE INDEX submissions_topic_status_idx ON submissions (topic_id, status);

CREATE TRIGGER submissions_set_updated_at
    BEFORE UPDATE ON submissions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Маппинг gRPC AnalyzeResponse.Status -> ml_status:
-- OK -> done; INSUFFICIENT_TEXT/INVALID_ARGUMENT/INTERNAL -> failed; MODEL_UNAVAILABLE/сбой gRPC или Redis -> unavailable.
CREATE TABLE check_reports (
    id                   uuid             PRIMARY KEY DEFAULT gen_random_uuid(),
    submission_id        uuid             NOT NULL REFERENCES submissions (id) ON DELETE CASCADE,
    gost_status          gost_status      NOT NULL,
    gost_errors_json     jsonb            NOT NULL DEFAULT '[]'::jsonb,
    ml_status            ml_status        NOT NULL DEFAULT 'queued',
    ai_probability_score double precision,
    ai_band              ai_band,
    ai_confidence        ai_confidence,
    ml_model_version     text,
    ml_message           text,
    flagged_chunks_json  jsonb            NOT NULL DEFAULT '[]'::jsonb,
    created_at           timestamptz      NOT NULL DEFAULT now(),
    updated_at           timestamptz      NOT NULL DEFAULT now(),

    CONSTRAINT check_reports_submission_uk        UNIQUE (submission_id),
    CONSTRAINT check_reports_ai_score_check       CHECK (ai_probability_score IS NULL OR ai_probability_score BETWEEN 0 AND 1),
    CONSTRAINT check_reports_gost_errors_check    CHECK (jsonb_typeof(gost_errors_json) = 'array'),
    CONSTRAINT check_reports_flagged_chunks_check CHECK (jsonb_typeof(flagged_chunks_json) = 'array'),
    CONSTRAINT check_reports_ml_state_check       CHECK (
        (
            ml_status = 'done'
            AND ai_probability_score IS NOT NULL
            AND ai_band IS NOT NULL
            AND ai_confidence IS NOT NULL
            AND ml_model_version IS NOT NULL
            AND btrim(ml_model_version) <> ''
        )
        OR (
            ml_status <> 'done'
            AND ai_probability_score IS NULL
            AND ai_band IS NULL
            AND ai_confidence IS NULL
            AND flagged_chunks_json = '[]'::jsonb
        )
    )
);

CREATE TRIGGER check_reports_set_updated_at
    BEFORE UPDATE ON check_reports
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE teacher_comments (
    id                     uuid           PRIMARY KEY DEFAULT gen_random_uuid(),
    submission_id          uuid           NOT NULL REFERENCES submissions (id) ON DELETE CASCADE,
    teacher_id             uuid           NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    comment_text           text           NOT NULL,
    submission_uploaded_at timestamptz(3) NOT NULL,
    created_at             timestamptz    NOT NULL DEFAULT now(),

    CONSTRAINT teacher_comments_text_check CHECK (char_length(comment_text) <= 5000 AND char_length(btrim(comment_text)) >= 1)
);

CREATE INDEX teacher_comments_submission_idx ON teacher_comments (submission_id, created_at);
CREATE INDEX teacher_comments_teacher_idx    ON teacher_comments (teacher_id);
