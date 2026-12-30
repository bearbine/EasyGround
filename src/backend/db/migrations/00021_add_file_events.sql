-- +goose Up
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete',
            'server_create', 'server_delete', 'server_start', 'server_stop', 'server_command',
            'server_settings', 'server_restart',
            'file_get', 'file_put', 'file_delete'
        )),
    DROP CONSTRAINT audit_log_target_check,
    ADD CONSTRAINT audit_log_target_check
        CHECK (char_length(target) BETWEEN 1 AND 1500);

-- +goose Down
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete',
            'server_create', 'server_delete', 'server_start', 'server_stop', 'server_command',
            'server_settings', 'server_restart'
        )) NOT VALID,
    DROP CONSTRAINT audit_log_target_check,
    ADD CONSTRAINT audit_log_target_check
        CHECK (char_length(target) BETWEEN 1 AND 500) NOT VALID;