# Runsom — заметка о комплекте документации

Файл с прежней объединённой спецификацией больше не является источником истины: он описывал старый расширенный MVP с сущностью `workout`, camelCase API и реальными выплатами.

Актуальные решения находятся в:

1. [`00_RUNSOM_AI_CONTEXT.md`](00_RUNSOM_AI_CONTEXT.md);
2. [`01_RUNSOM_PRODUCT_SPEC.md`](01_RUNSOM_PRODUCT_SPEC.md);
3. [`02_RUNSOM_API_CONTRACT.md`](02_RUNSOM_API_CONTRACT.md);
4. [`03_RUNSOM_BACKEND_ARCHITECTURE_AND_OPS.md`](03_RUNSOM_BACKEND_ARCHITECTURE_AND_OPS.md).
5. [`04_RUNSOM_YOOMONEY_WALLET_API_CONTRACT.md`](04_RUNSOM_YOOMONEY_WALLET_API_CONTRACT.md);
6. [`05_RUNSOM_DEPLOYMENT.md`](05_RUNSOM_DEPLOYMENT.md).

Текущий первый MVP использует:

- сущность `activity`;
- `/api/v1/activities`;
- JSON только в `snake_case`;
- статусы activity `processing`, `rejected`, `accepted`;
- PostgreSQL как хранилище и простую очередь;
- реальный payout через Wallet API ЮMoney.

Этот файл оставлен только для совместимости со старыми ссылками. Не прикладывать его как самостоятельную спецификацию.
