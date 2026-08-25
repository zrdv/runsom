# Runsom — краткий канонический контекст

**Актуально на:** 2026-08-26.

Runsom — личный однопользовательский сервис: Tracker отправляет физические активности, Backend проверяет их и выполняет выплату через Wallet API ЮMoney.

## Терминология и формат

- Каноническая сущность: `activity` / активность.
- Не использовать `workout` в новом коде и API.
- Маршруты: `/api/v1/activities`.
- JSON и PostgreSQL: только `snake_case`.
- Go: обычный Go-стиль (`Activity`, `StartedAt`).

## Текущий MVP

1. `POST /api/v1/activities` сохраняет активность как `processing` и возвращает `202`.
2. `GET /api/v1/activities` возвращает постраничную историю с пользовательским `outcome`.
3. `GET /api/v1/activities/{activity_id}` возвращает её подробное состояние.
4. `GET /api/v1/wallet` возвращает актуальный баланс StorageWallet в копейках.
5. Activity worker внутри того же Go-процесса обрабатывает `processing`.
6. Принятая активность атомарно получает `accepted` и payout на 1500 ₽.
7. Payout worker выполняет `request-payment` и `process-payment` через адаптер ЮMoney.

Статусы активности: `processing`, `rejected`, `accepted`; `simulated` сохранён для старых строк. Статусы выплаты: `pending`, `prepared`, `processing`, `succeeded`, `not_paid`.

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

## Выплата

- `150000` копеек должен получить адресат принятой активности.
- Комиссия ЮMoney учитывается как отдельная контрактная сумма.
- Недостаток денег означает окончательный `not_paid`: долг и поздняя выплата не создаются.
- Временные технические ошибки получают отложенный retry; внешние вызовы не выполняются внутри SQL-транзакции.

## Надёжность

- `activity.id` — primary key.
- Повторный ID возвращает `409 duplicate_activity`.
- PostgreSQL хранит состояние и служит простой очередью.
- Не запускать обработку только через `go process(activity)` из handler: незавершённая работа должна переживать перезапуск.

## Архитектура

- один Go-процесс: HTTP + две worker-goroutine;
- PostgreSQL;
- pgxpool;
- Goose SQL migrations;
- таблицы `activities` и `payouts`;
- слои domain, application, storage/postgres, transport/http и cmd.

## Не входит в текущий MVP

- версии правил;
- несколько платёжных провайдеров;
- автоматический внешний backup и сложный мониторинг;
- несколько пользователей;
- GPS и антифрод;
- микросервисы и message broker.

Текущий рабочий поток:

```text
POST → processing → activity worker → rejected или accepted+payout
→ payout worker → succeeded/not_paid → GET
```

OAuth scope, методы `account-info`, `request-payment`, `process-payment` и правила повторов зафиксированы в `04_RUNSOM_YOOMONEY_WALLET_API_CONTRACT.md`. Backend-адаптер и полный асинхронный поток проверены реальной успешной выплатой.

## Текущее состояние

- Domain и unit-тесты готовы.
- PostgreSQL, pgxpool, Goose и миграции `activities`/`payouts` готовы.
- Сценарии активности и state machine выплаты готовы.
- PostgreSQL store атомарно создаёт payout и безопасно сохраняет его переходы; операции покрыты интеграционными тестами.
- `POST /api/v1/activities`, постраничный `GET /api/v1/activities` и `GET /api/v1/activities/{activity_id}` реализованы и покрыты HTTP-тестами.
- Два worker запускаются вместе с HTTP-сервером и корректно останавливаются.
- `cmd/yoomoney-token` выпускает ограниченный OAuth-токен; Backend вызывает Wallet API.
- Backend читает актуальный баланс StorageWallet через `account-info` и возвращает его Tracker без раскрытия OAuth-токена.
- Готовы JSON-логи, health/readiness endpoints, Bearer-защита, Dockerfile и production Compose для `runsom.terminalka.org`.
- Не готов автоматический внешний backup PostgreSQL.
- Инструкция деплоя: `05_RUNSOM_DEPLOYMENT.md`.

При противоречии более новое решение пользователя важнее документа.
