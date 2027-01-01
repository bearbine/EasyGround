#!/usr/bin/env fish

function window --argument-names name command
    konsole --separate -p tabtitle=$name -e fish -C $command &
    disown
end

cd (path resolve (path dirname (status filename))/../..)

docker compose --env-file deploy/compose/.env -f deploy/compose/compose.yml up -d --wait
or exit 1

go -C src/backend build -o ../../bin/ ./cmd/keeper ./cmd/panel ./cmd/link ./cmd/runner ./cmd/client
or exit 1

window кипер bin/keeper
window панель "fish scripts/fish/panel.fish"
window линк bin/link
window раннер "bin/runner -host $EASYGROUND_HOST"
window клиент bin/client