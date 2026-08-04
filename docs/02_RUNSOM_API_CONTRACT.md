# Runsom — API-контракт Tracker ↔ Backend

**Версия API:** `/api/v1`  
**Назначение:** план контракта, не готовая OpenAPI-схема и не код.

## 1. Общие правила

### Базовый URL

Вводится в настройках Tracker, например:

```text
https://runsom.cloudown.ru
```

Не вшивается в приложение.

### Авторизация

Все `/api/v1/*`:

```http
Authorization: Bearer <tracker-api-token>
```

Исключения: `/health` и `/ready`.

### Формат

- запросы и ответы: JSON;
- время: RFC 3339 с offset;
- сервер хранит время как `timestamptz`/UTC;
- деньги в API рекомендуется передавать целым количеством копеек, например `150000`, чтобы не использовать float;
- идентификаторы — UUID/UUIDv7 либо совместимый уникальный строковый формат.

### Ошибки

Единый формат:

```json
{
  "error": {
    "code": "duplicate_workout",
    "message": "Workout already exists",
    "details": {}
  }
}
```

`message` предназначен для диагностики. UI должен ориентироваться на стабильный `code`.

## 2. Технические endpoints

### `GET /health`

Проверяет, что процесс жив.

Ответ `200`:

```json
{
  "status": "ok"
}
```

Не обращается к ЮMoney и не раскрывает конфигурацию.

### `GET /ready`

Проверяет готовность приложения и соединение с PostgreSQL.

Ответ `200`:

```json
{
  "status": "ready"
}
```

При недоступной БД — `503`.

## 3. Конфигурация клиента

### `GET /api/v1/config`

Возвращает только безопасные настройки отображения.

Ответ:

```json
{
  "apiVersion": "v1",
  "supportedWorkoutSchemaVersions": [1],
  "payoutMode": "dry-run",
  "currentRule": {
    "version": 1,
    "effectiveFrom": "2026-08-03T00:00:00Z",
    "minimumActiveDurationSeconds": 5400,
    "requiresSteps": true,
    "rewardAmountKopecks": 150000,
    "currency": "RUB"
  }
}
```

Не возвращать OAuth-токен, WW, master key и внутренние реквизиты.

## 4. Отправка тренировки

### `POST /api/v1/workouts`

Запрос:

```json
{
  "id": "019abcde-...",
  "startedAt": "2026-08-03T07:30:00+03:00",
  "finishedAt": "2026-08-03T09:12:15+03:00",
  "activeDurationSeconds": 5815,
  "totalDurationSeconds": 6135,
  "steps": 8420,
  "pauses": [
    {
      "startedAt": "2026-08-03T08:10:00+03:00",
      "finishedAt": "2026-08-03T08:15:20+03:00"
    }
  ],
  "deviceTimeZone": "Europe/Moscow",
  "schemaVersion": 1
}
```

Успех: `202 Accepted`.

```json
{
  "workoutId": "019abcde-...",
  "status": "processing",
  "receivedAt": "2026-08-03T06:15:00Z"
}
```

Повторный ID: `409 Conflict`.

```json
{
  "error": {
    "code": "duplicate_workout",
    "message": "Workout already exists",
    "details": {
      "workoutId": "019abcde-...",
      "existingStatus": "paid"
    }
  }
}
```

Tracker после `duplicate_workout` вызывает `GET /api/v1/workouts/{id}` и считает тренировку доставленной.

Неподдерживаемая схема: `422`.

```json
{
  "error": {
    "code": "unsupported_schema_version",
    "message": "Workout schema version is not supported",
    "details": {
      "received": 2,
      "supported": [1]
    }
  }
}
```

Некорректный JSON или отсутствие обязательного поля: `400 invalid_request`.

## 5. Получение тренировки

### `GET /api/v1/workouts/{workoutId}`

Пример принятой частично выплаченной тренировки:

```json
{
  "id": "019abcde-...",
  "status": "partially_paid",
  "startedAt": "2026-08-03T07:30:00+03:00",
  "finishedAt": "2026-08-03T09:12:15+03:00",
  "deviceTimeZone": "Europe/Moscow",
  "steps": 8420,
  "serverActiveDurationSeconds": 5815,
  "receivedAt": "2026-08-03T06:15:00Z",
  "validation": {
    "status": "accepted",
    "reasonCode": null,
    "ruleVersion": 1,
    "minimumActiveDurationSeconds": 5400
  },
  "reward": {
    "amountKopecks": 150000,
    "currency": "RUB"
  },
  "payout": {
    "id": "019payout-...",
    "status": "partially_paid",
    "paidAmountKopecks": 39217,
    "currency": "RUB",
    "mode": "live",
    "canRetry": false,
    "canRefreshStatus": false
  }
}
```

Пример отклонения:

```json
{
  "id": "019abcde-...",
  "status": "rejected",
  "steps": 0,
  "serverActiveDurationSeconds": 5815,
  "validation": {
    "status": "rejected",
    "reasonCode": "no_steps",
    "message": "Во время активности не зафиксированы шаги",
    "ruleVersion": 1
  },
  "reward": null,
  "payout": null
}
```

### Рекомендуемые итоговые `status`

- `processing`;
- `rejected`;
- `paid`;
- `partially_paid`;
- `earned_without_payment`;
- `simulated`;
- `manual_retry_required`;
- `payment_state_unknown`.

## 6. История

### `GET /api/v1/workouts`

Query-параметры MVP:

- `limit`;
- `cursor`;
- `status` — опционально.

Ответ:

```json
{
  "items": [],
  "nextCursor": null
}
```

Сортировка по `startedAt` или `receivedAt` от новых к старым. Выбрать один вариант и использовать последовательно; для пользовательской истории предпочтителен `startedAt`.

Список содержит краткую форму карточки. Подробности — через endpoint по ID.

## 7. Баланс и аккаунт

### `GET /api/v1/account`

Назначение: главный экран.

```json
{
  "storageWallet": {
    "balanceKopecks": 424217,
    "currency": "RUB",
    "updatedAt": "2026-08-03T18:40:00Z",
    "isStale": false
  },
  "payoutMode": "dry-run"
}
```

Поведение:

- бэкенд может сразу вернуть последний сохранённый баланс;
- затем обновить его через ЮMoney;
- Tracker показывает время обновления;
- API не возвращает номер WW и OAuth-токен.

Для ручного обновления можно использовать:

### `POST /api/v1/account/refresh`

Возвращает актуальный либо последний доступный баланс. Это опциональный endpoint MVP; допустимо обновлять баланс при обычном `GET /account`.

## 8. Статистика

### `GET /api/v1/stats`

```json
{
  "totalWorkouts": 18,
  "acceptedWorkouts": 12,
  "rejectedWorkouts": 6,
  "totalActiveDurationSeconds": 74220,
  "rewardedAmountKopecks": 1800000,
  "paidAmountKopecks": 1415000,
  "simulatedAmountKopecks": 300000,
  "currency": "RUB"
}
```

Не смешивать симулированные и реальные выплаты.

## 9. Операции, требующие внимания

Можно реализовать фильтром истории:

```http
GET /api/v1/workouts?status=manual_retry_required
```

или отдельным endpoint:

```http
GET /api/v1/attention
```

Для MVP предпочтителен фильтр истории: меньше API-поверхность.

## 10. Ручной повтор выплаты

### `POST /api/v1/payouts/{payoutId}/retry`

Допустим только при `manual_retry_required`.

Ответ `202`:

```json
{
  "payoutId": "019payout-...",
  "status": "processing"
}
```

Сервер:

- блокирует параллельный retry;
- проверяет, что исход прошлой попытки известен;
- получает текущий баланс SW;
- заново рассчитывает сумму;
- создаёт новую попытку с новым `request_id`;
- не создаёт новую награду.

Ошибки:

- `409 payout_not_retryable`;
- `409 payout_attempt_in_progress`;
- `409 previous_attempt_state_unknown`.

## 11. Проверка неизвестного статуса

### `POST /api/v1/payouts/{payoutId}/refresh-status`

Допустим при `payment_state_unknown` или продолжающемся состоянии ЮMoney.

Ответ `202` либо актуальный объект payout.

Этот endpoint не создаёт новую выплату и использует старый `request_id` текущей попытки.

## 12. Административный OAuth

Маршруты не входят в Tracker API и защищаются Traefik Basic Auth:

- `GET /admin/oauth/yoomoney/start`;
- `GET /admin/oauth/yoomoney/callback`.

Они:

- запускают браузерную авторизацию SW;
- запрашивают настроенные права;
- сохраняют новый OAuth-токен на сервере в зашифрованном виде;
- не возвращают токен в Tracker.

## 13. Коды ошибок MVP

### Общие

- `invalid_request`;
- `unauthorized`;
- `not_found`;
- `unsupported_schema_version`;
- `internal_error`.

### Тренировки

- `duplicate_workout`.

Бизнес-причины отклонения находятся в объекте тренировки, а не являются HTTP-ошибками:

- `insufficient_duration`;
- `no_steps`.

### Выплаты

- `payout_not_retryable`;
- `payout_attempt_in_progress`;
- `previous_attempt_state_unknown`.

## 14. Правила клиента при плохой сети

- Неотправленная тренировка остаётся в локальной очереди.
- Tracker автоматически отправляет её при появлении сети.
- Сетевой timeout не означает, что сервер не принял запрос.
- При повторе `duplicate_workout` трактуется как успешная доставка.
- Tracker периодически обновляет незавершённые серверные статусы.
- Серверные данные главнее локального кэша после успешной синхронизации.

## 15. Вне контракта MVP

Не требуются:

- login/refresh endpoints;
- WebSocket;
- push callback в Tracker;
- редактирование и удаление;
- загрузка GPS/акселерометрических треков;
- публичные административные endpoints;
- управление реквизитами кошельков из клиента.
