-- +goose Up
GRANT UPDATE (name, jar, java, memory, cores) ON TABLE public.servers TO easyground_app;

ALTER TABLE public.servers
    DROP CONSTRAINT servers_wanted_check,
    ADD CONSTRAINT servers_wanted_check
        CHECK (wanted IN ('running', 'stopped', 'deleted', 'restarting'));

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
        ));

-- +goose Down
REVOKE UPDATE (name, jar, java, memory, cores) ON TABLE public.servers FROM easyground_app;

UPDATE public.servers SET wanted = 'running' WHERE wanted = 'restarting';
ALTER TABLE public.servers
    DROP CONSTRAINT servers_wanted_check,
    ADD CONSTRAINT servers_wanted_check
        CHECK (wanted IN ('running', 'stopped', 'deleted'));

ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete',
            'server_create', 'server_delete', 'server_start', 'server_stop', 'server_command'
        )) NOT VALID;