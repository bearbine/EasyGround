-- +goose Up
GRANT UPDATE (disabled_at) ON TABLE public.users TO easyground_app;

-- +goose Down
REVOKE UPDATE (disabled_at) ON TABLE public.users FROM easyground_app;