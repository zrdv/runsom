# Runsom

Личный Go-сервис: принимает активности от Tracker, проверяет правило 90 минут и
шаги, затем асинхронно выполняет выплату через Wallet API ЮMoney.

Основные документы:

- [контекст проекта](docs/00_RUNSOM_AI_CONTEXT.md);
- [API-контракт](docs/02_RUNSOM_API_CONTRACT.md);
- [архитектура и эксплуатация](docs/03_RUNSOM_BACKEND_ARCHITECTURE_AND_OPS.md);
- [контракт Wallet API ЮMoney](docs/04_RUNSOM_YOOMONEY_WALLET_API_CONTRACT.md);
- [production-развёртывание](docs/05_RUNSOM_DEPLOYMENT.md);
- [полный API-контракт для Tracker](docs/06_RUNSOM_TRACKER_API.md).

Локальный PostgreSQL:

```bash
docker compose up -d postgres
```

Backend требует `DATABASE_URL`, номер целевого кошелька и два защищённых файла:
OAuth-токен ЮMoney и Bearer-токен Tracker API. Примеры переменных находятся в
`.env.example`.
