# Runsom — production-развёртывание

**Актуально на:** 2026-08-26.

Инструкция рассчитана на один VPS, существующий Traefik в Docker-сети `proxy`
и репозиторий проекта в Gitea `git.terminalka.org`.

## 1. Итоговая схема

```text
Tracker
   │ HTTPS + Bearer token
   ▼
Traefik (:443, Let's Encrypt)
   │ Docker network proxy
   ▼
Runsom (:8080, без host port)
   ├── Docker network backend ──► PostgreSQL (:5432, без host port)
   └── HTTPS ──► API ЮMoney
```

Наружу опубликованы только порты `80/443` существующего Traefik. Runsom и
PostgreSQL не имеют секции `ports` в production Compose.

## 2. Что уже зафиксировано в конфигурации

- публичное имя: `runsom.terminalka.org`;
- внешняя Docker-сеть: `proxy`;
- Traefik entrypoint: `websecure`;
- ACME resolver: `letsencrypt`;
- PostgreSQL: `17.11-alpine3.24`;
- логи: Docker `local`, максимум 5 файлов по 10 МБ на контейнер;
- перезапуск Backend и PostgreSQL: `unless-stopped`;
- миграции: отдельный одноразовый контейнер до запуска Backend;
- Backend работает без root, с read-only root filesystem и без Linux capabilities.

## 3. Подготовка DNS и Gitea

Создать `A`-запись:

```text
runsom.terminalka.org → публичный IPv4 VPS
```

`AAAA` добавляется только если HTTPS на VPS действительно доступен по IPv6.
Сертификат Traefik выпустит при первом запросе после запуска контейнера.

Локальную ветку после merge в `master` отправить в новый репозиторий Gitea.
Точный URL зависит от владельца репозитория, например:

```bash
git remote add terminalka ssh://git@git.terminalka.org/<owner>/runsom.git
git push -u terminalka master
```

## 4. Первый запуск на VPS

### 4.1. Получить проект

```bash
cd /opt/docker
git clone ssh://git@git.terminalka.org/<owner>/runsom.git
cd runsom
```

Подставить реального владельца Gitea вместо `<owner>`.

Проверить существующую сеть Traefik:

```bash
docker network inspect proxy >/dev/null
```

### 4.2. Создать несекретную production-конфигурацию

```bash
install -m 600 /dev/null .env.production
nano .env.production
```

Содержимое:

```dotenv
LOG_LEVEL=info
YOOMONEY_TARGET_ACCOUNT=номер_кошелька_получателя
```

OAuth-токен, пароль БД и Bearer-токен в `.env.production` не помещаются.

### 4.3. Создать secrets

```bash
install -d -m 700 secrets
openssl rand -hex 32 > secrets/postgres_password
openssl rand -hex 32 > secrets/runsom_api_token
install -m 600 /dev/null secrets/yoomoney_access_token
nano secrets/yoomoney_access_token
chmod 600 secrets/postgres_password secrets/runsom_api_token secrets/yoomoney_access_token
```

В `yoomoney_access_token` вставляется только ранее выпущенный access token.
Все три файла содержат ровно одно значение. Каталог `secrets` исключён из Git.

Bearer-токен из `secrets/runsom_api_token` нужно один раз передать Tracker.
Tracker добавляет его к каждому запросу `/api/v1/*`:

```http
Authorization: Bearer <содержимое runsom_api_token>
```

Backend и migration image работают как UID/GID `10001`. Обычный Compose
сохраняет host-владельца file-backed secret, поэтому после заполнения файлов их
нужно передать этому UID:

```bash
sudo chown 10001:10001 secrets/postgres_password secrets/runsom_api_token secrets/yoomoney_access_token
sudo chmod 600 secrets/postgres_password secrets/runsom_api_token secrets/yoomoney_access_token
```

Compose монтирует каждый secret только в нужные контейнеры и только для чтения
в `/run/secrets`. Не ослаблять host-права до `0644`: приложение намеренно
откажется запускаться с доступным группе или остальным пользователям секретом.

### 4.4. Подготовить каталог PostgreSQL

```bash
sudo install -d -m 700 /srv/appdata/runsom/postgres
```

Официальный образ PostgreSQL сам назначит внутреннему пользователю необходимые
права при первой инициализации пустого каталога.

### 4.5. Проверить и запустить

```bash
docker compose --env-file .env.production -f compose.production.yaml config --quiet
docker compose --env-file .env.production -f compose.production.yaml build
docker compose --env-file .env.production -f compose.production.yaml up -d
docker compose --env-file .env.production -f compose.production.yaml ps -a
```

Ожидаемое состояние:

- `postgres` — `running (healthy)`;
- `migrate` — `exited (0)`;
- `app` — `running (healthy)`.

Если `migrate` завершился не с кодом 0, Backend не запустится. Причину смотреть
так:

```bash
docker compose --env-file .env.production -f compose.production.yaml logs migrate
```

## 5. Проверка после запуска

Проверки инфраструктуры не требуют авторизации:

```bash
curl -i https://runsom.terminalka.org/health
curl -i https://runsom.terminalka.org/ready
```

Обе должны вернуть `200` и `{"status":"ok"}`. Запрос к API без токена должен
вернуть `401 unauthorized`:

```bash
curl -i https://runsom.terminalka.org/api/v1/activities/00000000-0000-4000-8000-000000000001
```

Проверка с токеном:

```bash
RUNSOM_API_TOKEN="$(sudo cat secrets/runsom_api_token)"
curl -i \
  -H "Authorization: Bearer ${RUNSOM_API_TOKEN}" \
  https://runsom.terminalka.org/api/v1/activities/00000000-0000-4000-8000-000000000001
unset RUNSOM_API_TOKEN
```

Здесь ожидается `404 not_found`: это подтверждает, что HTTPS, авторизация,
маршрутизация и обращение Backend к пустой БД работают.

## 6. Логи, healthcheck и перезапуск

Backend пишет JSON в stdout. Смотреть поток:

```bash
docker compose --env-file .env.production -f compose.production.yaml logs -f --tail=100 app
```

Ротацией занимается Docker, а не Go-процесс. Для каждого контейнера хранится не
более пяти файлов примерно по 10 МБ; старые автоматически удаляются. Формат
`local` также сжимает старые сегменты.

`restart: unless-stopped` перезапускает `app` и `postgres` после падения и после
перезапуска Docker daemon. Статус `unhealthy` сам по себе процесс не убивает:
Traefik перестаёт направлять трафик в неготовый Backend, а `/ready` снова станет
успешным после восстановления БД.

## 7. Обновление

Короткий набор команд без пояснений находится в
`07_RUNSOM_DEPLOYMENT_CHEATSHEET.md`.

Перед обновлением сначала сделать резервную копию:

```bash
install -d -m 700 backups
docker compose --env-file .env.production -f compose.production.yaml exec -T postgres \
  pg_dump -U runsom -d runsom -Fc > "backups/runsom-$(date +%Y%m%d-%H%M%S).dump"
chmod 600 backups/*.dump
```

Копия на том же VPS не защищает от потери VPS или диска. До постоянных реальных
выплат нужен ежедневный backup за пределы этого VPS или snapshot у хостера и
проверенная процедура восстановления.

Обновление приложения:

```bash
git pull --ff-only
docker compose --env-file .env.production -f compose.production.yaml build
docker compose --env-file .env.production -f compose.production.yaml up -d
docker compose --env-file .env.production -f compose.production.yaml ps -a
```

`migrate` повторно выполнит `goose up`; уже применённые миграции не запускаются
заново. `goose down` при обычном rollback не используется.

## 8. Ротация токенов

После замены `secrets/runsom_api_token` Tracker и Backend должны перейти на новое
значение вместе. Контейнер нужно пересоздать, потому что secret монтируется при
его создании:

```bash
sudo chown 10001:10001 secrets/runsom_api_token
sudo chmod 600 secrets/runsom_api_token
docker compose --env-file .env.production -f compose.production.yaml up -d --force-recreate app
```

То же правило действует для OAuth-токена ЮMoney. Секреты не выводятся в логи,
HTTP-ответы, Compose environment и Git.

## 9. Остановка

```bash
docker compose --env-file .env.production -f compose.production.yaml stop
docker compose --env-file .env.production -f compose.production.yaml start
```

`docker compose down` удалит контейнеры и внутреннюю сеть, но не каталог
`/srv/appdata/runsom/postgres`. Сам каталог PostgreSQL и файлы `secrets` вручную
не удаляются.
