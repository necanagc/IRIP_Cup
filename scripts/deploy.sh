#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if [ ! -f .env ] || [ ! -f backend-go/.env ] || [ ! -f certs/private.pem ]; then
    echo "Missing .env, backend-go/.env or certs/private.pem" >&2
    exit 1
fi

set -a
source .env
set +a

: "${DOMAIN:?}" "${ACME_EMAIL:?}"

prev=$(git rev-parse --short HEAD)
echo "Deploying from $prev..."
git pull --ff-only

envsubst '${DOMAIN} ${ACME_EMAIL}' < deployments/angie/angie.prod.conf.template > deployments/angie/angie.prod.conf

COMPOSE=(docker compose --env-file .env -f docker-compose.yml -f docker-compose.prod.yml)
"${COMPOSE[@]}" config --quiet

if docker ps -q -f name=^gostcontrol_db$ | grep -q .; then
    mkdir -p backups
    backup="backups/gostcontrol_$(date +%Y%m%d_%H%M%S).sql.gz"
    docker exec gostcontrol_db sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB"' \
        | gzip > "$backup.tmp"
    mv "$backup.tmp" "$backup"
    ls -1t backups/gostcontrol_*.sql.gz | tail -n +11 | xargs -r rm -f
fi

"${COMPOSE[@]}" up --build -d --remove-orphans
"${COMPOSE[@]}" up -d --wait --no-deps angie
docker exec gostcontrol_angie sh -c 'angie -t && angie -s reload'

curl -fsS http://127.0.0.1:8080/api/v1/health
echo
echo "Done (previous commit: $prev)"
