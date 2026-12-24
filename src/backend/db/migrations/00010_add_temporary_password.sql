-- +goose Up
ALTER TABLE public.users ADD COLUMN temp_password_until TIMESTAMPTZ;

GRANT INSERT (temp_password_until) ON TABLE public.users TO easyground_app;

-- +goose Down
ALTER TABLE public.users DROP COLUMN temp_password_until;