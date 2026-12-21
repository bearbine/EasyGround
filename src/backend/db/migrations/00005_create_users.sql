-- +goose Up
-- учетки панели
CREATE TABLE public.users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    --ток латин, цифры, и лен от 3 до 32
    username TEXT NOT NULL UNIQUE
        CHECK (username COLLATE "C" ~ '^[a-z0-9_-]{3,32}$'),
    
    --храним только хеш
    password_hash TEXT NOT NULL
        CHECK (password_hash LIKE '$argon2id$%'),

    --роль определяет права
    role TEXT NOT NULL
        CHECK (role IN ('admin', 'user')),
    
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    --null пока учетка активна
    disabled_at TIMESTAMPTZ
);

--приложуха читает при входе и создает новый юзеров
GRANT SELECT ON TABLE public.users TO easyground_app;
GRANT INSERT (username, password_hash, role) ON TABLE public.users TO easyground_app;

-- +goose Down
DROP TABLE public.users;