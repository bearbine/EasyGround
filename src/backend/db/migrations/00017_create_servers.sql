-- +goose Up
CREATE TABLE public.servers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL
        CHECK (
            char_length(name) BETWEEN 1 AND 100
            AND btrim(name) <> ''
        ),
    owner_id UUID NOT NULL REFERENCES public.users (id), -- хозяин, ему можно врубать и вырубать
    host_id UUID NOT NULL REFERENCES public.hosts (id), -- на каком пк стоит
    port INTEGER NOT NULL
        CHECK (port BETWEEN 25565 AND 25664),

    jar TEXT NOT NULL
        CHECK (jar COLLATE "C" ~ '^[A-Za-z0-9][A-Za-z0-9._+-]{0,99}[.]jar$'),
    java INTEGER NOT NULL
        CHECK (java IN (8, 17, 21, 25)),
    memory INTEGER NOT NULL
        CHECK (memory >= 4), -- гб
    cores INTEGER NOT NULL
        CHECK (cores >= 2),

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (host_id, port)
);

CREATE INDEX servers_owner_id_idx ON public.servers (owner_id);

GRANT SELECT ON TABLE public.servers TO easyground_app;
GRANT INSERT (name, owner_id, host_id, port, jar, java, memory, cores) ON TABLE public.servers TO easyground_app;

ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete',
            'server_create', 'server_delete', 'server_start', 'server_stop'
        ));

-- +goose Down
DROP TABLE public.servers;
ALTER TABLE public.audit_log
    DROP CONSTRAINT audit_log_event_check,
    ADD CONSTRAINT audit_log_event_check
        CHECK (event IN (
            'login', 'token_reuse', 'token_stolen',
            'user_create', 'user_disable', 'user_enable',
            'password_reset', 'password_change',
            'host_create', 'host_rename', 'host_delete'
        )) NOT VALID;