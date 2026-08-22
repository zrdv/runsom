# Runsom — краткий канонический контекст

**Актуально на:** 2026-08-22.

Runsom — личный однопользовательский сервис: Tracker отправляет физические активности, Backend проверяет их и в первом MVP назначает симулированную награду.

## Терминология и формат

- Каноническая сущность: `activity` / активность.
- Не использовать `workout` в новом коде и API.
- Маршруты: `/api/v1/activities`.
- JSON и PostgreSQL: только `snake_case`.
- Go: обычный Go-стиль (`Activity`, `StartedAt`).

## Текущий MVP

1. `POST /api/v1/activities` сохраняет активность как `processing` и возвращает `202`.
2. `GET /api/v1/activities/{activity_id}` возвращает её состояние.
3. Worker внутри того же Go-процесса обрабатывает `processing`.
4. `GET /api/v1/activities` возвращает историю.
5. Принятая активность получает симулированную награду 1500 ₽.

Статусы: `processing`, `rejected`, `simulated`.

## Проверка активности

Сервер вычисляет:

```text
active_duration = finished_at - started_at - sum(pauses.duration)
```

Активность принята, когда:

- `active_duration >= 5400` секунд;
- `steps > 0`.

Решения: `accepted`, `insufficient_duration`, `no_steps`. При двух нарушениях приоритет имеет длительность.

Клиентские длительности не являются источником решения.

## Награда

- `150000` копеек за принятую активность.
- Только симуляция, без вызова платёжного сервиса.
- Нет частичных выплат, комиссий, долгов, повторов и версий правил.

## Надёжность

- `activity.id` — primary key.
- Повторный ID возвращает `409 duplicate_activity`.
- PostgreSQL хранит состояние и служит простой очередью.
- Не запускать обработку только через `go process(activity)` из handler: незавершённая работа должна переживать перезапуск.

## Архитектура

- один Go-процесс: HTTP + одна worker-goroutine;
- PostgreSQL;
- pgxpool;
- Goose SQL migrations;
- одна основная таблица `activities`;
- слои domain, application, storage/postgres, transport/http и cmd.

## Не входит в текущий MVP

- реальные переводы ЮMoney;
- payout/reward/rule tables;
- версии правил;
- OAuth и баланс;
- сложная платёжная идемпотентность;
- несколько пользователей;
- GPS и антифрод;
- микросервисы и message broker.

Эти возможности рассматриваются только после рабочего потока:

```text
POST → processing → worker → rejected/simulated → GET
```

Технический spike API кошелька ЮMoney уже завершён реальным успешным переводом. Проверенный OAuth scope, методы `account-info`, `request-payment`, `process-payment` и правила повторов зафиксированы в `04_RUNSOM_YOOMONEY_WALLET_API_CONTRACT.md`. Это подтверждает внешний контракт, но не означает готовность production-выплат и не расширяет границу текущего MVP.

## Текущее состояние

- Domain и unit-тесты готовы.
- PostgreSQL, pgxpool, Goose и миграция `activities` готовы.
- `SubmitActivity`, `GetActivity` и `ProcessActivity` готовы.
- PostgreSQL store создаёт и читает активности, выбирает следующую `processing`-строку и сохраняет результат worker; операции покрыты интеграционными тестами.
- `POST /api/v1/activities` и `GET /api/v1/activities/{activity_id}` реализованы и покрыты HTTP-тестами.
- Worker запускается вместе с HTTP-сервером и корректно останавливается.
- `cmd/yoomoney-token` выпускает ограниченный OAuth-токен; Wallet API проверен реальным переводом, но не подключён к Backend.
- Не готовы история активностей, health/readiness endpoints, Bearer-защита Tracker API и production-развёртывание.
- Следующая задача: `GET /api/v1/activities` — последние 50 записей по `received_at DESC`.

При противоречии более новое решение пользователя важнее документа.
