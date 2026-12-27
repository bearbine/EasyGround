-- +goose Up
ALTER TABLE public.servers
    ADD COLUMN wanted TEXT NOT NULL DEFAULT 'stopped'
        CHECK (wanted IN ('running', 'stopped', 'deleted'));

GRANT UPDATE (wanted) ON TABLE public.servers TO easyground_app;
GRANT DELETE ON TABLE public.servers TO easyground_app;

-- +goose Down
REVOKE DELETE ON TABLE public.servers FROM easyground_app;
ALTER TABLE public.servers DROP COLUMN wanted;