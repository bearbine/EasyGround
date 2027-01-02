#!/usr/bin/env fish

function window --argument-names name command
    konsole --separate -p tabtitle=$name -e fish -C $command &
    disown
end

cd (path resolve (path dirname (status filename))/../..)

docker compose --env-file deploy/compose/.env -f deploy/compose/compose.yml up -d --wait
or exit 1

go -C src/backend build -o ../../bin/ ./cmd/keeper ./cmd/panel ./cmd/gate ./cmd/door ./cmd/link ./cmd/runner ./cmd/client
or exit 1

window кипер bin/keeper
window панель "fish scripts/fish/panel.fish"
window гейт bin/gate
window дверь bin/door
window линк bin/link
window раннер "bin/runner -host $EASYGROUND_HOST -keeper $EASYGROUND_KEEPER"
#жду пока панель ответит
#потому что иногда клиент спешит и вылетает потому что панель не успела инит сделать
curl -sf --retry 10 --retry-delay 1 --retry-all-errors http://127.0.0.1:8080/healthz
window клиент bin/client