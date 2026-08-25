# Runsom API для Tracker

**Актуально на:** 2026-08-26.

**Статус:** фактический внешний контракт текущего Backend. Документ можно
целиком передавать проекту Tracker.

## 1. Подключение

Production base URL:

```text
https://runsom.terminalka.org
```

Все бизнес-маршруты начинаются с:

```text
/api/v1
```

Tracker должен использовать только HTTPS и не отключать проверку
TLS-сертификата.

### Авторизация

Каждый запрос к `/api/v1/*` обязан содержать:

```http
Authorization: Bearer <runsom_api_token>
```

Важно:

- `Bearer` пишется именно с заглавной буквы;
- после него ровно один пробел;
- токен статический, общий для одного Tracker и Runsom;
- токен нельзя логировать;
- на мобильном устройстве его следует хранить в защищённом хранилище ОС, а не в обычных настройках приложения.

Рекомендуемые заголовки:

```http
Authorization: Bearer <token>
Accept: application/json
Content-Type: application/json
```

Без правильного токена Backend возвращает:

```http
HTTP/1.1 401 Unauthorized
WWW-Authenticate: Bearer
Content-Type: application/json
```

```json
{
  "error": {
    "code": "unauthorized",
    "message": "valid Bearer token is required"
  }
}
```

### Проверка токена при настройке Tracker

```http
GET /api/v1/auth/check
Authorization: Bearer <runsom_api_token>
```

Endpoint проверяет только Bearer-токен и не обращается к PostgreSQL.

Ответы:

- `204 No Content` — токен принят;
- `401 Unauthorized` и `error.code = "unauthorized"` — токен отсутствует или
  неверен;
- `404 Not Found` — указан неправильный адрес либо Backend ещё не поддерживает
  этот контракт;
- сетевая ошибка или `5xx` — проверить токен сейчас невозможно, но это не
  означает, что он неверен.

Tracker сохраняет новый токен только после успешного `2xx`. Токен передаётся
только в заголовке `Authorization`, не помещается в URL и не записывается в логи.

## 2. Общие форматы

### JSON

Все поля используют `snake_case`.

### Время

Все временные значения передаются в RFC 3339 с timezone offset:

```text
2026-08-24T10:00:00+03:00
2026-08-24T07:00:00Z
```

Tracker должен разбирать время как момент времени, а не сравнивать исходные
строки: Backend может вернуть тот же момент с другим timezone offset.

### Деньги

Все суммы передаются целым числом копеек:

```text
10000  = 100 ₽
150000 = 1500 ₽
```

Нельзя использовать `double` или `float` для денежных вычислений.

### UUID

`activity.id` создаёт Tracker.

Требования:

- ненулевой валидный UUID;
- глобально уникален для каждой активности;
- создаётся один раз;
- сохраняется локально;
- не меняется при повторной отправке.

Рекомендуется UUID v4 или v7.

Критически важно: при timeout нельзя генерировать новый UUID. Иначе одна
физическая активность может превратиться в две выплаты.

## 3. Создание активности

```http
POST /api/v1/activities
```

### Тело запроса

```json
{
  "id": "10000000-0000-4000-8000-000000000001",
  "started_at": "2026-08-24T10:00:00+03:00",
  "finished_at": "2026-08-24T11:40:00+03:00",
  "active_duration_seconds": 5700,
  "total_duration_seconds": 6000,
  "steps": 7000,
  "pauses": [
    {
      "started_at": "2026-08-24T10:30:00+03:00",
      "finished_at": "2026-08-24T10:35:00+03:00"
    }
  ],
  "device_timezone": "Europe/Moscow",
  "schema_version": 1
}
```

### Поля

| Поле | Тип | Обязательно | Значение |
|---|---:|---:|---|
| `id` | UUID | да | Стабильный ID активности от Tracker |
| `started_at` | RFC 3339 | да | Начало активности |
| `finished_at` | RFC 3339 | да | Окончание активности |
| `active_duration_seconds` | integer | нет | Клиентское диагностическое значение |
| `total_duration_seconds` | integer | нет | Клиентское диагностическое значение |
| `steps` | integer | да | Количество шагов |
| `pauses` | array | да | Паузы, обязательно `[]`, если пауз нет |
| `device_timezone` | string | да | IANA timezone, например `Europe/Moscow` |
| `schema_version` | integer | да | Сейчас только `1` |

`active_duration_seconds` и `total_duration_seconds` Backend не использует при
принятии решения. Источник истины — `started_at`, `finished_at` и `pauses`.

### Требования к паузам

Backend вычитает продолжительность каждой паузы:

```text
active_duration =
    finished_at
    - started_at
    - сумма(finished_at - started_at для каждой паузы)
```

Tracker обязан самостоятельно гарантировать:

- `finished_at >= started_at`;
- у паузы окончание не раньше начала;
- паузы находятся внутри активности;
- паузы не пересекаются;
- одна пауза не отправляется дважды;
- при отсутствии пауз отправляется `[]`, не `null`.

Backend пока не исправляет пересекающиеся или некорректные паузы автоматически.

### Успешный ответ

Backend только сохраняет активность. Бизнес-проверка и выплата происходят
асинхронно.

```http
HTTP/1.1 202 Accepted
Content-Type: application/json
```

```json
{
  "activity_id": "10000000-0000-4000-8000-000000000001",
  "status": "processing",
  "received_at": "2026-08-24T07:00:01.123456Z"
}
```

После `202` Tracker должен считать активность надёжно доставленной и начать
polling по её ID.

## 4. Идемпотентность и повтор POST

Если активность с таким UUID уже существует:

```http
HTTP/1.1 409 Conflict
```

```json
{
  "error": {
    "code": "duplicate_activity",
    "message": "Activity already exists"
  }
}
```

Для Tracker `409 duplicate_activity` является подтверждением доставки, а не
пользовательской ошибкой.

После него нужно:

1. не создавать новый UUID;
2. не отправлять новую копию активности;
3. вызвать `GET /api/v1/activities/{id}`;
4. продолжить работу с уже существующей активностью.

Правильный поток при timeout:

```text
POST с ID X
    ↓ timeout / обрыв сети
повторить POST с тем же ID X
    ├── 202 → сохранено
    └── 409 duplicate_activity → уже было сохранено
```

## 5. Получение состояния активности

```http
GET /api/v1/activities/{activity_id}
```

Пример:

```http
GET /api/v1/activities/10000000-0000-4000-8000-000000000001
Authorization: Bearer <token>
Accept: application/json
```

### Активность ещё проверяется

```json
{
  "id": "10000000-0000-4000-8000-000000000001",
  "status": "processing",
  "outcome": "processing",
  "simulated": false,
  "started_at": "2026-08-24T10:00:00+03:00",
  "finished_at": "2026-08-24T11:40:00+03:00",
  "steps": 7000,
  "received_at": "2026-08-24T07:00:01.123456Z",
  "server_active_duration_seconds": null,
  "decision": null,
  "reward_amount_kopecks": null,
  "payout": null
}
```

### Активность отклонена

```json
{
  "id": "20000000-0000-4000-8000-000000000002",
  "status": "rejected",
  "outcome": "rejected",
  "simulated": false,
  "started_at": "2026-08-24T12:00:00+03:00",
  "finished_at": "2026-08-24T12:30:00+03:00",
  "steps": 1500,
  "received_at": "2026-08-24T09:30:01Z",
  "server_active_duration_seconds": 1800,
  "decision": "insufficient_duration",
  "reward_amount_kopecks": null,
  "payout": null
}
```

Это терминальное состояние. Выплаты не будет.

### Активность принята, выплата выполняется

```json
{
  "id": "10000000-0000-4000-8000-000000000001",
  "status": "accepted",
  "outcome": "processing",
  "simulated": false,
  "started_at": "2026-08-24T10:00:00+03:00",
  "finished_at": "2026-08-24T11:40:00+03:00",
  "steps": 7000,
  "received_at": "2026-08-24T07:00:01Z",
  "server_active_duration_seconds": 6000,
  "decision": "accepted",
  "reward_amount_kopecks": null,
  "payout": {
    "status": "pending",
    "amount_kopecks": 150000,
    "credited_amount_kopecks": null,
    "failure_reason": null
  }
}
```

`activity.status = accepted` ещё не означает, что деньги пришли. Результат
нужно читать из `payout.status`.

### Выплата успешна

```json
{
  "id": "10000000-0000-4000-8000-000000000001",
  "status": "accepted",
  "outcome": "paid",
  "simulated": false,
  "started_at": "2026-08-24T10:00:00+03:00",
  "finished_at": "2026-08-24T11:40:00+03:00",
  "steps": 7000,
  "received_at": "2026-08-24T07:00:01Z",
  "server_active_duration_seconds": 6000,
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

Это терминальное состояние. Деньги зачислены.

### Выплата окончательно не выполнена

```json
{
  "id": "10000000-0000-4000-8000-000000000001",
  "status": "accepted",
  "outcome": "not_paid",
  "simulated": false,
  "started_at": "2026-08-24T10:00:00+03:00",
  "finished_at": "2026-08-24T11:40:00+03:00",
  "steps": 7000,
  "received_at": "2026-08-24T07:00:01Z",
  "server_active_duration_seconds": 6000,
  "decision": "accepted",
  "reward_amount_kopecks": null,
  "payout": {
    "status": "not_paid",
    "amount_kopecks": 150000,
    "credited_amount_kopecks": null,
    "failure_reason": "insufficient_funds"
  }
}
```

Это терминальное состояние.

Runsom не держит долгов:

- активность остаётся принятой;
- выплата считается окончательно невыполненной;
- после пополнения кошелька автоматической выплаты не будет;
- Tracker должен прекратить polling этой активности.

## 6. Состояния activity

| `status` | Значение | Терминальный |
|---|---|---:|
| `processing` | Активность сохранена и ожидает проверки | нет |
| `rejected` | Активность не прошла правило | да |
| `accepted` | Активность прошла правило, создан payout | зависит от payout |
| `simulated` | Старое состояние симулированного MVP | да |

Для нового пустого production PostgreSQL статус `simulated` возникать не должен,
но Tracker желательно уметь его прочитать для совместимости.

### Пользовательский результат

`outcome` объединяет технические состояния activity и payout:

| `outcome` | Отображение Tracker | Терминальный |
|---|---|---:|
| `processing` | В обработке | нет |
| `paid` | Оплачено | да |
| `not_paid` | Без оплаты | да |
| `rejected` | Отклонено | да |

`simulated=true` означает старую симулированную награду. Она отображается как
`paid` с отдельной иконкой и пояснением, что реальный перевод не выполнялся.
Русские строки локализует Tracker; Backend возвращает только машинные значения.

### Решения

| `decision` | Значение |
|---|---|
| `accepted` | Активность прошла проверку |
| `insufficient_duration` | Активное время меньше 90 минут |
| `no_steps` | `steps <= 0` |

Если одновременно недостаточно времени и нет шагов, Backend возвращает:

```text
insufficient_duration
```

## 7. Состояния payout

| `payout.status` | Значение | Действие Tracker |
|---|---|---|
| `pending` | Выплата создана, но ещё не подготовлена | продолжать polling |
| `prepared` | Провайдер подготовил выплату | продолжать polling |
| `processing` | Результат перевода временно неизвестен | продолжать polling |
| `succeeded` | Деньги зачислены | завершить polling |
| `not_paid` | Окончательная невыплата | завершить polling |

`prepared` может существовать очень недолго, но клиент обязан корректно его
обрабатывать.

### Причины `not_paid`

| `failure_reason` | Значение |
|---|---|
| `insufficient_funds` | На кошельке Runsom недостаточно денег |
| `provider_refused` | ЮMoney окончательно отказал по другой причине |

Обе причины окончательные. Tracker не должен ожидать поздней выплаты.

### Денежные поля payout

| Поле | Когда заполнено |
|---|---|
| `amount_kopecks` | Всегда при наличии payout |
| `credited_amount_kopecks` | Только при `succeeded` |
| `failure_reason` | Только при `not_paid` |

После успеха Tracker отображает фактически зачисленную сумму из
`credited_amount_kopecks`. `amount_kopecks` показывает назначенную сумму и не
должен хардкодиться: серверное правило может измениться.

## 8. Полная клиентская state machine

```text
локальная activity
      │
      │ POST
      ▼
202 processing ─────────────┐
                            │ GET polling
409 duplicate_activity ─────┘
                            ▼
                   activity.processing
                     ┌──────┴──────┐
                     ▼             ▼
              activity.rejected  activity.accepted
                  TERMINAL           │
                                     ▼
                              payout.pending
                                     │
                              payout.prepared
                                     │
                             payout.processing
                               ┌─────┴─────┐
                               ▼           ▼
                       payout.succeeded  payout.not_paid
                           TERMINAL         TERMINAL
```

Терминальные условия в коде Tracker:

```text
outcome IN (paid, not_paid, rejected)
```

## 9. Polling

Webhook и WebSocket не используются. Polling является штатным способом работы.

Рекомендуемая стратегия:

1. после `202` или `409` сразу сделать первый GET;
2. первые 10 секунд опрашивать раз в секунду;
3. затем опрашивать раз в 5 секунд, пока экран открыт;
4. в фоне постоянный polling не нужен;
5. при следующем открытии приложения обновить все незавершённые активности;
6. прекратить polling при терминальном состоянии.

Некоторые временные ошибки платёжного провайдера повторяются Backend примерно
через минуту, поэтому `processing` payout может сохраняться дольше обычного.

На экране истории Tracker обновляет текущую страницу раз в 5 секунд, только если
на ней есть хотя бы один `outcome=processing`. Polling прекращается при уходе с
экрана, сворачивании приложения или исчезновении незавершённых элементов.
При открытии экрана выполняется один свежий запрос; ручное обновление также
доступно пользователю.

Tracker не должен назначать собственный deadline, после которого помечает
выплату проваленной. Только Backend определяет `succeeded` или `not_paid`.

## 10. Ошибки

Стандартный JSON ошибки:

```json
{
  "error": {
    "code": "invalid_request",
    "message": "Request body is invalid"
  }
}
```

У объекта `error` сейчас только два поля:

- `code`;
- `message`.

Поля `details` нет.

Клиентская логика должна опираться на HTTP status и `error.code`, а не на
английский `message`.

| HTTP | `error.code` | Значение | Повторять |
|---:|---|---|---:|
| 400 | `invalid_request` | Некорректный JSON, поля или UUID | нет |
| 401 | `unauthorized` | Нет токена или токен неверен | нет, запросить настройку |
| 404 | `not_found` | Активность не существует | зависит от истории отправки |
| 409 | `duplicate_activity` | Активность уже сохранена | считать доставленной, сделать GET |
| 422 | `unsupported_schema_version` | Backend не поддерживает версию Tracker | нет, требуется обновление |
| 500 | `internal_error` | Внутренняя ошибка Backend | да |
| 502 | `wallet_unavailable` | Не удалось получить баланс StorageWallet | да |
| 503 | — | `/ready`: PostgreSQL недоступен | да |

Неподдерживаемый HTTP-метод возвращает `405`. Ответ `405`, а также собственные
ответы Traefik `502/504`, могут быть не в JSON — HTTP-клиент не должен
безусловно декодировать любое тело как Runsom error.

### Что делать с `404`

Если POST никогда не был подтверждён:

- повторить POST с тем же UUID.

Если ранее был получен `202` или `409`, но GET возвращает `404`:

- не создавать новый UUID;
- повторить GET позднее;
- показать техническую ошибку, если ситуация сохраняется.

## 11. Повторы сетевых запросов

Повторять можно при:

- timeout;
- DNS/сетевой ошибке;
- обрыве соединения;
- HTTP `500`, `502`, `503`, `504`;
- потенциальном будущем `429`.

Рекомендуемый backoff для POST:

```text
1s → 2s → 5s → 10s → 30s → 60s
```

Желательно добавить небольшой случайный jitter.

Очередь неотправленных активностей должна храниться на диске и переживать
перезапуск Tracker.

Нельзя автоматически повторять как новые операции:

- `400`;
- `401`;
- `422`.

`409` не повторяется: после него выполняется GET.

## 12. Health endpoints

Эти маршруты не требуют Bearer-токена.

### Проверка процесса

```http
GET /health
```

Успех:

```http
200 OK
```

```json
{
  "status": "ok"
}
```

### Проверка готовности и PostgreSQL

```http
GET /ready
```

Готов:

```http
200 OK
```

```json
{
  "status": "ok"
}
```

Не готов:

```http
503 Service Unavailable
```

```json
{
  "status": "unavailable"
}
```

Tracker не обязан вызывать health endpoints перед бизнес-запросом. Они полезны
для диагностики, но между `/ready` и следующим запросом состояние всё равно
может измениться.

## 13. История активностей

```http
GET /api/v1/activities?page=1&page_size=20
Authorization: Bearer <token>
```

Параметры:

- `page` — номер страницы с единицы, по умолчанию `1`;
- `page_size` — размер страницы, по умолчанию `20`, максимум `100`.

Новые activity идут первыми. Порядок стабилен: `started_at DESC, id DESC`.
В историю входят все activity, включая `processing`.

```json
{
  "activities": [
    {
      "id": "10000000-0000-4000-8000-000000000001",
      "outcome": "paid",
      "simulated": false,
      "finished_at": "2026-08-24T11:40:00+03:00",
      "active_duration_seconds": 6000,
      "paid_amount_kopecks": 150000
    },
    {
      "id": "20000000-0000-4000-8000-000000000002",
      "outcome": "rejected",
      "simulated": false,
      "finished_at": "2026-08-24T09:00:00+03:00",
      "active_duration_seconds": 1800,
      "paid_amount_kopecks": null
    }
  ],
  "pagination": {
    "page": 1,
    "page_size": 20,
    "has_next": false
  }
}
```

`paid_amount_kopecks` заполнен только для успешной реальной выплаты либо старой
явно обозначенной симуляции. Для подробностей Tracker вызывает
`GET /api/v1/activities/{activity_id}`.

Неверные параметры возвращают `400 invalid_request`. Страница за пределами
истории возвращает `200` с пустым `activities` и `has_next=false`.

## 14. Баланс StorageWallet

```http
GET /api/v1/wallet
Authorization: Bearer <token>
```

Backend делает свежий запрос ЮMoney `account-info` и возвращает фактический
доступный баланс StorageWallet:

```json
{
  "balance_kopecks": 25000,
  "currency": "RUB"
}
```

`balance_kopecks` — целое количество копеек; `25000` означает 250 ₽. Tracker
не получает OAuth-токен ЮMoney и номер StorageWallet.

При недоступности или некорректном ответе ЮMoney Backend возвращает:

```http
502 Bad Gateway
```

```json
{
  "error": {
    "code": "wallet_unavailable",
    "message": "Wallet balance is temporarily unavailable"
  }
}
```

Tracker запрашивает баланс при открытии соответствующего экрана, по ручному
обновлению и после перехода выплаты в `paid`. При ошибке последнее успешно
полученное значение не стирается. Постоянный polling не нужен.

## 15. Что API сейчас не поддерживает

Не реализованы:

- удаление активности;
- изменение активности;
- ручной повтор `not_paid`;
- отмена выплаты;
- WebSocket;
- webhook;
- push-уведомления;
- регистрация и пользовательские аккаунты;
- несколько пользователей;
- несколько получателей.

Tracker может хранить локальный кеш истории, но Backend остаётся источником
фактического результата activity и payout.

## 16. Требования к модели Tracker

Минимальная локальная модель активности должна хранить:

```text
id
started_at
finished_at
steps
pauses
device_timezone
schema_version

delivery_status
last_delivery_attempt_at
last_delivery_error

server_status
server_active_duration_seconds
decision
received_at

payout_status
payout_amount_kopecks
credited_amount_kopecks
payout_failure_reason

last_synced_at
```

Полезные локальные `delivery_status`:

```text
pending
sending
delivered
syncing
complete
failed_permanently
```

`delivered` означает, что Tracker получил `202` или `409`. Это не означает, что
активность принята или деньги выплачены.

## 17. Важные правила реализации Tracker

1. Одна физическая активность — один неизменяемый UUID.
2. Сетевая ошибка не означает, что POST не был сохранён.
3. Все повторы POST используют тот же UUID.
4. `409 duplicate_activity` считается успешной доставкой.
5. `accepted` не означает успешную выплату.
6. Успешная выплата определяется только по `payout.status = succeeded`.
7. `not_paid` окончателен; Runsom не создаёт долг.
8. Деньги отображаются из полей API в копейках.
9. Неизвестное enum-значение не должно ронять приложение — использовать локальный fallback `unknown`.
10. Токен не должен попадать в логи, crash reports или analytics.
11. Для Flutter Web API сейчас не готов: отсутствует CORS и обработка browser preflight. Flutter Android/iOS/desktop может обращаться напрямую.
12. Источник истины для результата активности и выплаты — Backend; исходная запись активности и очередь доставки остаются в Tracker.
