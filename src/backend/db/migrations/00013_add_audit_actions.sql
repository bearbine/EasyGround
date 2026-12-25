-- +goose Up
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete'
        )),
    ADD COLUMN target TEXT
        CHECK (char_length(target) BETWEEN 1 AND 250);

GRANT INSERT (target) ON TABLE public.audit_log TO easyground_app;

-- +goose Down
ALTER TABLE public.audit_log
    DROP COLUMN target,
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN ('login', 'token_reuse')) NOT VALID;