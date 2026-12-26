-- +goose Up
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete'
        ));

ALTER TABLE public.sessions ADD COLUMN stolen_at TIMESTAMPTZ;
GRANT UPDATE (stolen_at) ON TABLE public.sessions TO easyground_app;

-- +goose Down
ALTER TABLE public.sessions DROP COLUMN stolen_at;
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete'
        )) NOT VALID;