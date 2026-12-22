-- +goose Up
-- журнал: кто, когда и откуда входил
CREATE TABLE public.audit_log (
    --номер по порядку
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    --ивент зона
    event TEXT NOT NULL
        CHECK (event IN ('login')),


    --true вошел false отказ
    success BOOLEAN NOT NULL,

    --null - неизвестное если что
    username TEXT
        CHECK (username COLLATE "C" ~ '^[a-z0-9_-]{3,32}$'),
    
    --адрес с которого входили 
    addr INET NOT NULL
);

--апп только читает и добавляет, менять или удалять не может
GRANT SELECT ON TABLE public.audit_log TO easyground_app;
GRANT INSERT (event,success,username,addr) ON TABLE public.audit_log TO easyground_app;

-- +goose Down
DROP TABLE public.audit_log;