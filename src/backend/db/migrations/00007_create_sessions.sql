-- +goose Up
-- сессия один вход с одного девайса
CREATE TABLE public.sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES public.users (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL 
        CHECK (expires_at > created_at),
    closed_at TIMESTAMPTZ
);

CREATE TABLE public.session_tokens (
    hash BYTEA PRIMARY KEY -- sha-256 - token =32
        CHECK (octet_length(hash) = 32),
    session_id UUID NOT NULL REFERENCES public.sessions(id),
    kind TEXT NOT NULL
        CHECK (kind IN ('access','refresh')),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ 
);
--апп ТОЛЬКО создает сессии и закрывает их
GRANT SELECT ON TABLE public.sessions TO easyground_app;
GRANT INSERT (user_id,expires_at) ON TABLE public.sessions TO easyground_app;
GRANT UPDATE (closed_at) ON TABLE public.sessions TO easyground_app;

--токен можно выдать и отметить юзаным
--как с презиком
GRANT SELECT ON TABLE public.session_tokens TO easyground_app;
GRANT INSERT (hash,session_id,kind,expires_at) ON TABLE public.session_tokens TO easyground_app;
GRANT UPDATE (used_at) ON TABLE public.session_tokens TO easyground_app;

-- +goose Down
DROP TABLE public.session_tokens;
DROP TABLE public.sessions;