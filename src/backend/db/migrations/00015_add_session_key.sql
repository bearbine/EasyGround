-- +goose Up
DELETE FROM public.sessions;

ALTER TABLE public.sessions
    ADD COLUMN key_hash BYTEA NOT NULL
        CHECK (octet_length(key_hash) = 32);

GRANT INSERT (key_hash) ON TABLE public.sessions TO easyground_app;

-- +goose Down
ALTER TABLE public.sessions DROP COLUMN key_hash;