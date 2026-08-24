# Runsom Backend — архитектура и эксплуатация первого MVP

**Актуально на:** 2026-08-21.

## 1. Архитектурный стиль

Backend — модульный монолит на Go:

- один OS-процесс;
- HTTP-сервер;
- одна фоновая worker-goroutine;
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
   - `simulated` с `reward_amount_kopecks = 150000`.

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

### Таблица `activities`

Таблица содержит:

- UUID от Tracker как primary key;
- исходные времена, шаги, паузы и метаданные;
- статус;
- серверную активную длительность;
- решение;
- симулированную награду;
- `received_at` и `updated_at`.

Допустимые статусы:

- `processing`;
- `rejected`;
- `simulated`.

Частичный индекс по `received_at WHERE status = 'processing'` поддерживает выбор следующей работы.

Отдельные таблицы очереди, rewards, payouts и rule versions в первом MVP не нужны.

## 5. Worker и очередь

Worker — обычный Go-объект с методом `Run(ctx)` и циклом. Он запускается в `main`:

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

Текущие переменные:

```text
DATABASE_URL
TEST_DATABASE_URL
```

Позже перед публичным развёртыванием добавятся адрес HTTP-сервера и hash API-токена.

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

## 10. Идемпотентность

Primary key `activities.id` является первым уровнем защиты.

PostgreSQL unique violation преобразуется в application-ошибку существующей активности, затем HTTP возвращает `409 duplicate_activity`.

Повторный запрос не изменяет уже существующую строку.

## 11. Транзакции

Первый INSERT одной строки атомарен сам по себе.

Сохранение результата worker выполняется одним `UPDATE`. При добавлении нескольких связанных таблиц транзакционные границы пересматриваются.

Никаких внешних сетевых вызовов внутри PostgreSQL-транзакций в будущем делать нельзя.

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
- позднее — выбор и завершение следующей работы.

Тест запускается только при `TEST_DATABASE_URL` и удаляет свои строки.

### Ручная проверка

- `curl` для POST и GET;
- перезапуск Backend между сохранением и обработкой;
- проверка восстановления `processing`.

## 15. Развёртывание

На VPS:

- отдельный Compose-проект;
- Go app и PostgreSQL в закрытой сети;
- порт PostgreSQL наружу не публикуется;
- HTTPS и routing обеспечивает Traefik;
- новый volume означает чистую БД;
- сначала запускается PostgreSQL, затем `goose up`, затем app.

До появления ценных данных сложная backup-система не нужна. Перед реальными денежными операциями стратегия backup и восстановления становится обязательной отдельной задачей.

## 16. Осознанно отложено

- интеграция с ЮMoney;
- OAuth и шифрование токена;
- реальный баланс;
- payouts и payout attempts;
- частичные выплаты и комиссии;
- ручные повторы;
- неизвестные денежные состояния;
- версии правил;
- несколько Backend replicas;
- брокер сообщений;
- сложный мониторинг.

Эти решения не должны усложнять код до готовности симулированного вертикального потока.
