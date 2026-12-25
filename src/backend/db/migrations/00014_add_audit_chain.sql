-- +goose Up
ALTER TABLE public.audit_log
    ADD COLUMN mac BYTEA NOT NULL
        CHECK (octet_length(mac) = 32);

GRANT INSERT (mac) ON TABLE public.audit_log TO easyground_app;

-- +goose Down
ALTER TABLE public.audit_log DROP COLUMN mac;