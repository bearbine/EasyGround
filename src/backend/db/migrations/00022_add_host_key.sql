-- +goose Up
ALTER TABLE public.hosts
    ADD COLUMN key BYTEA CHECK (octet_length(key) = 32);

GRANT UPDATE (key) ON TABLE public.hosts TO easyground_app;

ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete', 'host_key',
            'server_create', 'server_delete', 'server_start', 'server_stop', 'server_command',
            'server_settings', 'server_restart',
            'file_get', 'file_put', 'file_delete'
        ));

-- +goose Down
ALTER TABLE public.hosts DROP COLUMN key;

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
        )) NOT VALID;