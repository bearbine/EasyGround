-- +goose Up
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete',
            'server_create', 'server_delete', 'server_start', 'server_stop', 'server_command'
        )),
    DROP CONSTRAINT audit_log_target_check,
    ADD CONSTRAINT audit_log_target_check
        CHECK (char_length(target) BETWEEN 1 AND 500);

-- +goose Down
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete',
            'server_create', 'server_delete', 'server_start', 'server_stop'
        )) NOT VALID,
    DROP CONSTRAINT audit_log_target_check,
    ADD CONSTRAINT audit_log_target_check
        CHECK (char_length(target) BETWEEN 1 AND 250) NOT VALID;