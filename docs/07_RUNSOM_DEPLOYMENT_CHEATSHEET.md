# Runsom — шпаргалка обновления production

**Актуально на:** 2026-08-26.

Полное объяснение развёртывания находится в `05_RUNSOM_DEPLOYMENT.md`.

## 1. Локальная машина

```bash
git switch master
git status --short
go test ./...
git push origin master
```

Пушить нужно в тот remote, из которого VPS выполняет `git pull`.

## 2. VPS: перейти в проект и проверить состояние

```bash
cd /opt/docker/runsom
git status --short
```

## 3. VPS: сделать локальный backup PostgreSQL

```bash
install -d -m 700 backups
RUNSOM_BACKUP_FILE="backups/runsom-$(date +%Y%m%d-%H%M%S).dump"
docker compose --env-file .env.production -f compose.production.yaml exec -T postgres \
  pg_dump -U runsom -d runsom -Fc > "${RUNSOM_BACKUP_FILE}"
chmod 600 "${RUNSOM_BACKUP_FILE}"
unset RUNSOM_BACKUP_FILE
```

## 4. VPS: получить и запустить обновление

```bash
git pull --ff-only
docker compose --env-file .env.production -f compose.production.yaml config --quiet
docker compose --env-file .env.production -f compose.production.yaml build
docker compose --env-file .env.production -f compose.production.yaml up -d
docker compose --env-file .env.production -f compose.production.yaml ps -a
```

Ожидается:

- `postgres` — `running (healthy)`;
- `migrate` — `exited (0)`;
- `app` — `running (healthy)`.

## 5. VPS: проверить обновление

```bash
curl -fsS https://runsom.terminalka.org/health
curl -fsS https://runsom.terminalka.org/ready
RUNSOM_API_TOKEN="$(sudo cat secrets/runsom_api_token)"
curl -fsS \
  -H "Authorization: Bearer ${RUNSOM_API_TOKEN}" \
  "https://runsom.terminalka.org/api/v1/activities?page=1&page_size=20"
unset RUNSOM_API_TOKEN
```

## 6. Если обновление не поднялось

```bash
docker compose --env-file .env.production -f compose.production.yaml ps -a
docker compose --env-file .env.production -f compose.production.yaml logs --tail=100 migrate app
```
