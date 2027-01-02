set -l script_dir (path dirname (status filename))
set -l root (path resolve "$script_dir/../..")
set -l compose "$root/deploy/compose"

set -l password (docker compose --env-file "$compose/.env" -f "$compose/compose.yml" config --environment | python3 -c 'import sys; from urllib.parse import quote; p = next((line.rstrip("\n").split("=", 1)[1] for line in sys.stdin if line.startswith("EASYGROUND_APP_PASSWORD=")), ""); sys.exit(1) if not p else print(quote(p, safe=""))')
or exit 1

set -lx DATABASE_URL "postgres://easyground_app:$password@127.0.0.1:5432/easyground?sslmode=disable"
set -lx KEEPER_SOCKET "$XDG_RUNTIME_DIR/easyground-keeper.sock"
set -lx AUDIT_CHECKPOINT "$HOME/.local/share/easyground/audit.checkpoint"
set -lx GATE_SOCKET "$XDG_RUNTIME_DIR/easyground-gate.sock"
set -lx DOOR_SOCKET "$XDG_RUNTIME_DIR/easyground-door.sock"

$root/bin/panel $argv