#!/usr/bin/env fish

#определяем корень проекта относительно самого скрипта
#чтобы постоянно не ебаться с путями
set -l script_dir (path dirname (status filename))
set -l root (path resolve "$script_dir/../..")
set -l compose "$root/deploy/compose"

#подключеине держим только под админом в тестовой базе
set -lx TEST_DATABASE_URL "postgres://easyground_admin@127.0.0.1:5432/easyground_test?sslmode=disable"
set -lx PGPASSWORD (docker compose --env-file "$compose/.env" -f "$compose/compose.yml" config --format json | python3 -c 'import json,sys; print(json.load(sys.stdin)["services"]["postgres"]["environment"]["POSTGRES_PASSWORD"])') 
or exit 1

if test -z "$PGPASSWORD"
    echo "Не удалось получить пароль для postgres из docker compose"
    exit 1
end
#получавем отдельный пароль прикладной роли и кодирование для URI
set -l app_password (docker compose --env-file "$compose/.env" -f "$compose/compose.yml" config --environment | python3 -c 'import sys; from urllib.parse import quote; p = next((line.rstrip("\n").split("=", 1)[1] for line in sys.stdin if line.startswith("EASYGROUND_APP_PASSWORD=")), ""); sys.exit(1) if not p else print(quote(p, safe=""))')
or exit 1

set -lx TEST_APP_DATABASE_URL "postgres://easyground_app:$app_password@127.0.0.1:5432/easyground_test?sslmode=disable"
#по умолчанию тестим хранилище, а с первым словом app всю панель
set -l package ./internal/panel/storage/postgres
if test "$argv[1]" = app
    set package ./internal/panel/app
    set -e argv[1]
end

#стартуем тесты с переданным арг
go -C "$root/src/backend" test -v -count=1 $package $argv