# Runsom — API-контракт первого MVP

**Актуально на:** 2026-08-26.

**Формат JSON:** только `snake_case`.

## 1. Общие правила

Базовый URL:

```text
https://runsom.terminalka.org
```

API:

```text
/api/v1
```

Запросы и ответы используют:

```http
Content-Type: application/json
```

Внутренние секреты и параметры PostgreSQL никогда не возвращаются клиенту.

Все маршруты `/api/v1/*` защищены:

```http
Authorization: Bearer <api_token>
```

Проверка токена при настройке Tracker:

```http
GET /api/v1/auth/check
```

Успех — `204 No Content`. Отсутствующий или неверный токен возвращает `401` с
кодом `unauthorized`. Endpoint не проверяет PostgreSQL и не заменяет `/ready`.

## 2. Формат ошибок

```json
{
  "error": {
    "code": "invalid_request",
    "message": "Request body is invalid",
    "details": {}
  }
}
```

Поле `details` может быть пустым объектом.

## 3. Health endpoints

### `GET /health`

Проверяет, что процесс работает.

```json
{
  "status": "ok"
}
```

### `GET /ready`

Проверяет готовность процесса и соединение с PostgreSQL.

Успех — `200`, неготовность — `503`.

## 4. Создание активности

### `POST /api/v1/activities`

Запрос:

```json
{
  "id": "019abcde-0000-7000-8000-000000000001",
  "started_at": "2026-08-21T07:30:00+03:00",
  "finished_at": "2026-08-21T09:12:15+03:00",
  "active_duration_seconds": 5815,
  "total_duration_seconds": 6135,
  "steps": 8420,
  "pauses": [
    {
      "started_at": "2026-08-21T08:10:00+03:00",
      "finished_at": "2026-08-21T08:15:20+03:00"
    }
  ],
  "device_timezone": "Europe/Moscow",
  "schema_version": 1
}
```

Обязательны:

- `id`;
- `started_at`;
- `finished_at`;
- `steps`;
- `pauses`;
- `device_timezone`;
- `schema_version`.

`pauses` может быть пустым массивом, но не должен отсутствовать.

`active_duration_seconds` и `total_duration_seconds` необязательны и не участвуют в серверном решении.

Успех — `202 Accepted`:

```json
{
  "activity_id": "019abcde-0000-7000-8000-000000000001",
  "status": "processing",
  "received_at": "2026-08-21T06:15:00Z"
}
```

HTTP-запрос заканчивается после надёжного сохранения. Проверка активности выполняется worker позднее.

### Повторный ID

`409 Conflict`:

```json
{
  "error": {
    "code": "duplicate_activity",
    "message": "Activity already exists",
    "details": {
      "activity_id": "019abcde-0000-7000-8000-000000000001",
      "existing_status": "processing"
    }
  }
}
```

После этого Tracker вызывает GET по тому же ID и считает активность доставленной.

### Неподдерживаемая схема

`422 Unprocessable Entity`:

```json
{
  "error": {
    "code": "unsupported_schema_version",
    "message": "Activity schema version is not supported",
    "details": {
      "received": 2,
      "supported": [1]
    }
  }
}
```

Некорректный JSON или отсутствие обязательного поля возвращает `400 invalid_request` и не создаёт строку.

## 5. Получение активности

### `GET /api/v1/activities/{activity_id}`

Во время обработки:

```json
{
  "id": "019abcde-0000-7000-8000-000000000001",
  "status": "processing",
  "outcome": "processing",
  "simulated": false,
  "started_at": "2026-08-21T07:30:00+03:00",
  "finished_at": "2026-08-21T09:12:15+03:00",
  "steps": 8420,
  "received_at": "2026-08-21T06:15:00Z",
  "server_active_duration_seconds": null,
  "decision": null,
  "reward_amount_kopecks": null,
  "payout": null
}
```

Отклонённая активность:

```json
{
  "id": "019abcde-0000-7000-8000-000000000001",
  "status": "rejected",
  "outcome": "rejected",
  "simulated": false,
  "started_at": "2026-08-21T07:30:00+03:00",
  "finished_at": "2026-08-21T08:00:00+03:00",
  "steps": 1500,
  "received_at": "2026-08-21T06:15:00Z",
  "server_active_duration_seconds": 1800,
  "decision": "insufficient_duration",
  "reward_amount_kopecks": null,
  "payout": null
}
```

Принятая активность:

```json
{
  "id": "019abcde-0000-7000-8000-000000000001",
  "status": "accepted",
  "outcome": "paid",
  "simulated": false,
  "started_at": "2026-08-21T07:30:00+03:00",
  "finished_at": "2026-08-21T09:12:15+03:00",
  "steps": 8420,
  "received_at": "2026-08-21T06:15:00Z",
  "server_active_duration_seconds": 5815,
  "decision": "accepted",
  "reward_amount_kopecks": null,
  "payout": {
    "status": "succeeded",
    "amount_kopecks": 150000,
    "credited_amount_kopecks": 150000,
    "failure_reason": null
  }
}
```

`activity.status = accepted` означает, что активность прошла бизнес-проверку и
для неё создана выплата. Результат движения денег находится в отдельном объекте
`payout`; статус активности после выплаты не меняется.

`outcome` объединяет activity и payout для интерфейса Tracker: `processing`,
`paid`, `not_paid` или `rejected`. `simulated=true` помечает старую
симулированную награду, при которой реальный перевод не выполнялся.

`payout` равен `null`, пока активность обрабатывается, а также для отклонённой
активности. Для принятой активности объект содержит:

- `status` — `pending`, `prepared`, `processing`, `succeeded` либо `not_paid`;
- `amount_kopecks` — назначенная сумма к зачислению;
- `credited_amount_kopecks` — фактически зачисленная сумма только при `succeeded`;
- `failure_reason` — нормализованная причина только при `not_paid`.

`reward_amount_kopecks` сохранён для совместимости со старым симулированным
MVP и не описывает реальную выплату.

Неизвестный ID — `404 not_found`.

## 6. История

### `GET /api/v1/activities`

Запрос:

```http
GET /api/v1/activities?page=1&page_size=20
```

`page` по умолчанию равен `1`; `page_size` по умолчанию равен `20` и не может
превышать `100`. Сортировка: `started_at DESC, id DESC`. В ответ входят все
activity, включая ещё обрабатываемые.

```json
{
  "activities": [
    {
      "id": "019abcde-0000-7000-8000-000000000001",
      "outcome": "paid",
      "simulated": false,
      "finished_at": "2026-08-21T09:12:15+03:00",
      "active_duration_seconds": 5815,
      "paid_amount_kopecks": 150000
    }
  ],
  "pagination": {
    "page": 1,
    "page_size": 20,
    "has_next": false
  }
}
```

`outcome`: `processing`, `paid`, `not_paid` или `rejected`. Неверная пагинация
возвращает `400 invalid_request`. Cursor pagination, точный `total` и фильтры
добавляются только при реальной потребности.

## 7. Баланс StorageWallet

### `GET /api/v1/wallet`

Backend синхронно читает актуальный баланс авторизованного StorageWallet через
ЮMoney `account-info`. Tracker не получает OAuth-токен и номер кошелька.

Успех — `200 OK`:

```json
{
  "balance_kopecks": 25000,
  "currency": "RUB"
}
```

Сумма всегда является целым количеством копеек. Ответ не кешируется Backend.
Ошибка или недоступность ЮMoney возвращает `502 wallet_unavailable`.

## 8. Статусы и решения

Статусы активности:

- `processing`;
- `rejected`;
- `simulated` — старый симулированный поток;
- `accepted` — активность принята и для неё создана реальная выплата.

Статусы выплаты:

- `pending`;
- `prepared`;
- `processing`;
- `succeeded`;
- `not_paid`.

Решения:

- `accepted`;
- `insufficient_duration`;
- `no_steps`.

## 9. Коды ошибок

- `invalid_request`;
- `unauthorized`;
- `not_found`;
- `unsupported_schema_version`;
- `duplicate_activity`;
- `wallet_unavailable`;
- `internal_error`.

Бизнес-решение `rejected` находится в объекте активности и не является HTTP-ошибкой.

## 10. Правила клиента при плохой сети

- Неотправленная активность остаётся в локальной очереди.
- Timeout не означает, что POST не был сохранён.
- Повтор выполняется с тем же `activity.id`.
- `duplicate_activity` трактуется как подтверждение доставки.
- После `processing` Tracker периодически вызывает GET или обновляет статус при следующем открытии.

## 11. Вне контракта первого MVP

- OAuth endpoints;
- ручные повторы выплат;
- статистика отдельным endpoint;
- версии правил;
- WebSocket и push.
