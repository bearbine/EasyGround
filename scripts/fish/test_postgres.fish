#!/usr/bin/env fish

#определяем корень проекта относительно самого скрипта
#чтобы постоянно не ебаться с путями
set -l script_dir (patch dirname (status filename))
set -l root (patch resolve "$script_dir/../..")
set -l compose "$root/deploy/compose"

#подключеине держим только под админом в тестовой базе
set -lx TEST_DATABASE_URL "postgres://easyground_admin@127.0.0.1:5432/easyground_test?sslmode=disable"
set -lx PGPASSWORD (docker compose --env-file "$compose/.env" -f "$compose/compose.yml" config --format json | python3 -c 'import json,sys; print(json.load(sys.stdin)["services"]["postgres"]["environment"]["POSTGRES_PASSWORD"])') 
or exit 1

if test -z "$PGPASSWORD"
    echo "Не удалось получить пароль для postgres из docker compose"
    exit 1
end

#стартуем тесты с переданным арг
go -C "$root/src/backend" test -v -count=1 ./internal/panel/storage/postgres $argv