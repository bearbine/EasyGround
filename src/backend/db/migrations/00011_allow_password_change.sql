-- +goose Up
GRANT UPDATE (password_hash, temp_password_until) ON TABLE public.users TO easyground_app;

-- +goose Down
REVOKE UPDATE (password_hash, temp_password_until) ON TABLE public.users FROM easyground_app;