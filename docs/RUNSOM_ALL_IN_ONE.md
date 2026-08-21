# Runsom — заметка о комплекте документации

Файл с прежней объединённой спецификацией больше не является источником истины: он описывал старый расширенный MVP с сущностью `workout`, camelCase API и реальными выплатами.

Актуальные решения находятся в:

1. [`00_RUNSOM_AI_CONTEXT.md`](00_RUNSOM_AI_CONTEXT.md);
2. [`01_RUNSOM_PRODUCT_SPEC.md`](01_RUNSOM_PRODUCT_SPEC.md);
3. [`02_RUNSOM_API_CONTRACT.md`](02_RUNSOM_API_CONTRACT.md);
4. [`03_RUNSOM_BACKEND_ARCHITECTURE_AND_OPS.md`](03_RUNSOM_BACKEND_ARCHITECTURE_AND_OPS.md).

Текущий первый MVP использует:

- сущность `activity`;
- `/api/v1/activities`;
- JSON только в `snake_case`;
- статусы `processing`, `rejected`, `simulated`;
- PostgreSQL как хранилище и простую очередь;
- симулированную награду без реального платёжного сервиса.

Этот файл оставлен только для совместимости со старыми ссылками. Не прикладывать его как самостоятельную спецификацию.
