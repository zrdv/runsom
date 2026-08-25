# Runsom Backend — архитектура и эксплуатация production MVP

**Актуально на:** 2026-08-26.

## 1. Архитектурный стиль

Backend — модульный монолит на Go:

- один OS-процесс;
- HTTP-сервер;
- две фоновые worker-goroutine;
- PostgreSQL;
- без отдельного брокера сообщений.

Один процесс не означает один системный поток. Go runtime выполняет HTTP handlers и worker как goroutines.

## 2. Структура кода

```text
cmd/runsom/                  сборка зависимостей и запуск
internal/domain/             Activity, статусы, решения и правила
internal/application/        SubmitActivity и последующие use cases
internal/storage/postgres/   pgxpool repositories
internal/transport/http/     DTO, handlers и router
migrations/                  Goose SQL migrations
```

Зависимости направляются внутрь:

```text
HTTP → application → domain
PostgreSQL adapter → application/domain
main → собирает всё вместе
```

## 3. Основной поток

### Приём активности

1. Handler декодирует и технически проверяет JSON.
2. `SubmitActivity` вызывает PostgreSQL store.
3. Store вставляет строку `processing` и возвращает `received_at`.
4. Handler отвечает `202 Accepted`.

Бизнес-проверка в HTTP-запросе не выполняется.

### Обработка

1. Worker периодически ищет самую раннюю строку `processing`.
2. Application processor вызывает `domain.EvaluateActivity`.
3. Store атомарно сохраняет серверную длительность и итог:
   - `rejected` с причиной;
   - `accepted` и новый `pending` payout на 150000 копеек.

Payout worker отдельно выполняет подготовку и подтверждение платежа через
абстракцию провайдера. ЮMoney находится во внешнем адаптере, а не в domain.

Сценарий чтения баланса через отдельную application-абстракцию синхронно
вызывает `account-info`. HTTP получает только нормализованные копейки и валюту;
OAuth-токен и номер StorageWallet наружу не передаются.

Если процесс остановился до сохранения результата, строка остаётся `processing` и будет обработана после запуска.

## 4. PostgreSQL

### Локальная разработка

PostgreSQL запускается через `compose.yaml`. Именованный volume сохраняет данные после `stop` и обычного `down`.

Команды:

```bash
docker compose up -d postgres
docker compose stop postgres
docker compose start postgres
docker compose down
```

`docker compose down -v` удаляет volume и данные, поэтому не используется без явного намерения очистить БД.

### Таблицы `activities` и `payouts`

`activities` содержит:

- UUID от Tracker как primary key;
- исходные времена, шаги, паузы и метаданные;
- статус;
- серверную активную длительность;
- решение;
- старое поле симулированной награды для обратной совместимости;
- `received_at` и `updated_at`.

Допустимые статусы:

- `processing`;
- `rejected`;
- `accepted`;
- `simulated` для старых строк.

Частичный индекс по `received_at WHERE status = 'processing'` поддерживает выбор следующей работы.
Индекс по `(started_at DESC, id DESC)` поддерживает стабильное постраничное
чтение пользовательской истории.

`payouts` хранит состояние выплаты, сумму, контрактную сумму с комиссией,
фактически зачисленную сумму, идентификаторы провайдера и расписание retry.

## 5. Worker и очередь

Activity worker и payout worker — обычные Go-объекты с методом `Run(ctx)` и циклом.

```go
go activityWorker.Run(ctx)
```

PostgreSQL является очередью. Простейший выбор:

```sql
SELECT ...
FROM activities
WHERE status = 'processing'
ORDER BY received_at
LIMIT 1;
```

Пока работает один процесс и один worker, параллельный захват задач не требуется. Перед несколькими экземплярами Backend понадобится атомарный claim, например `FOR UPDATE SKIP LOCKED` и отдельное состояние обработки.

Domain-правило не помещается в worker: worker только находит работу и вызывает application processor.

## 6. Миграции Goose

- SQL-файлы находятся в `migrations/`.
- Миграции выполняются до запуска новой версии приложения.
- `goose status` показывает состояние.
- `goose up` применяет новые миграции.
- После появления ценных данных применённые миграции не редактируются; создаётся следующий файл.

На новом VPS создаётся новый volume и пустая база. Goose создаёт схему, но не переносит локальные данные.

## 7. pgxpool

Backend использует `pgxpool.Pool`, потому что HTTP handlers могут обращаться к БД одновременно.

При запуске:

1. прочитать `DATABASE_URL`;
2. создать pool;
3. выполнить `Ping`;
4. завершить запуск с понятной ошибкой, если PostgreSQL недоступен;
5. закрыть pool при остановке.

## 8. Конфигурация

Для локального запуска используется:

```text
DATABASE_URL
TEST_DATABASE_URL
```

В production строка БД собирается из `DATABASE_HOST`, `DATABASE_NAME`,
`DATABASE_USER` и `DATABASE_PASSWORD_FILE`. API и OAuth-токены читаются из
`RUNSOM_API_TOKEN_FILE` и `YOOMONEY_ACCESS_TOKEN_FILE`.

Секреты не коммитятся. `.env.example` содержит только пример локальной конфигурации.

## 9. HTTP

Для первого MVP достаточно стандартного `net/http`; внешний router не требуется.

Go ServeMux поддерживает маршруты вида:

```go
mux.HandleFunc("POST /api/v1/activities", handler.SubmitActivity)
```

Handler отвечает только за транспорт:

- декодирование;
- обязательные поля и `schema_version`;
- вызов application use case;
- преобразование известных ошибок в HTTP;
- JSON-ответ.

Handler не выполняет SQL и бизнес-проверку длительности.
Endpoint `GET /api/v1/wallet` также не обращается к PostgreSQL: он вызывает
application-сценарий с десятисекундным deadline и нормализует недоступность
ЮMoney в `502 wallet_unavailable`.

## 10. Идемпотентность

Primary key `activities.id` является первым уровнем защиты.

PostgreSQL unique violation преобразуется в application-ошибку существующей активности, затем HTTP возвращает `409 duplicate_activity`.

Повторный запрос не изменяет уже существующую строку.

## 11. Транзакции

Первый INSERT activity одной строки атомарен сам по себе. Принятие активности
и создание связанного payout выполняются в одной PostgreSQL-транзакции: нельзя
сохранить `accepted` без обязательства выплаты или payout без принятой activity.

Каждый переход payout сохраняется отдельным условным `UPDATE`, который проверяет
ожидаемое предыдущее состояние. Внешние вызовы ЮMoney никогда не выполняются
внутри PostgreSQL-транзакции.

## 12. Время

- PostgreSQL: `timestamptz`;
- API: RFC 3339 с timezone offset;
- внутреннее сравнение: `time.Time`;
- `received_at` выставляет PostgreSQL;
- серверная длительность хранится целыми секундами.

## 13. Структурированные логи

Backend пишет логи в stdout по одной JSON-записи на событие. Минимальный
уровень задаётся переменной `LOG_LEVEL`: `debug`, `info`, `warn` или `error`;
по умолчанию используется `info`.

Логируются:

- запуск и остановка процесса, HTTP-сервера и workers;
- HTTP method, route, path, status, размер ответа и длительность;
- принятие и отклонение активности;
- безопасные переходы выплаты, включая retry, `succeeded` и `not_paid`;
- ошибки хранилища, HTTP и внешнего платёжного провайдера.

Пустые опросы очереди не логируются. Access token, номера кошельков,
`request_id`, `payment_id`, тела HTTP-запросов и строки подключения не должны
попадать в логи.

## 14. Тестирование

### Unit

- граница 90 минут;
- шаги;
- паузы;
- приоритет причины;
- application use cases через fake store;
- HTTP handlers через `httptest`.

### PostgreSQL integration

- настоящий INSERT/SELECT;
- статус `processing`;
- JSONB пауз;
- duplicate UUID;
- выбор activity и payout, транзакционное создание payout и все его переходы.

Тест запускается только при `TEST_DATABASE_URL` и удаляет свои строки.

### Ручная проверка

- `curl` для POST и GET;
- перезапуск Backend между сохранением и обработкой;
- проверка восстановления `processing`.

## 15. Развёртывание

Production-конфигурация находится в `compose.production.yaml`: PostgreSQL живёт
только во внутренней сети, Runsom доступен Traefik через внешнюю сеть `proxy`,
а миграции должны успешно завершиться до старта Backend. API закрыт длинным
Bearer-токеном; `/health` и `/ready` доступны без него.

Пошаговая инструкция, secrets, Gitea, лог-ротация и обновление описаны в
`docs/05_RUNSOM_DEPLOYMENT.md`. Перед постоянными реальными выплатами обязателен
проверенный backup PostgreSQL за пределами VPS.

## 16. Осознанно отложено

- автоматический внешний backup;
- шифрование OAuth-токена;
- ручная операционная панель;
- версии правил;
- несколько Backend replicas;
- брокер сообщений;
- сложный мониторинг.

Эти решения добавляются только при подтверждённой эксплуатационной потребности.
