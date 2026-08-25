# Комплект спецификации Runsom

Файлы:

1. `00_RUNSOM_AI_CONTEXT.md` — короткая каноническая инструкция для загрузки в ИИ.
2. `01_RUNSOM_PRODUCT_SPEC.md` — бизнес-логика и пользовательское поведение MVP.
3. `02_RUNSOM_API_CONTRACT.md` — план API Runsom Tracker ↔ Backend.
4. `03_RUNSOM_BACKEND_ARCHITECTURE_AND_OPS.md` — архитектура, данные, безопасность и эксплуатация.
5. `04_RUNSOM_YOOMONEY_WALLET_API_CONTRACT.md` — реализованный контракт OAuth и реального перевода через API кошелька ЮMoney.
6. `05_RUNSOM_DEPLOYMENT.md` — production Compose, Traefik, secrets и деплой через Gitea.
7. `06_RUNSOM_TRACKER_API.md` — полный внешний контракт и правила интеграции Tracker с Backend.
8. `07_RUNSOM_DEPLOYMENT_CHEATSHEET.md` — короткий набор команд для стандартного обновления production.
9. `TODO.md` — приоритетный технический backlog и зафиксированные направления будущего API.

`RUNSOM_ALL_IN_ONE.md` оставлен только как указатель для совместимости со старыми ссылками и не является самостоятельной спецификацией.

Рекомендуемое использование:

- для обычной новой сессии с ИИ сначала прикладывать `00_RUNSOM_AI_CONTEXT.md`;
- для работы над экраном/логикой продукта дополнительно прикладывать product spec;
- для Flutter↔Go интеграции — API contract;
- для бэкенда, БД и Docker — architecture and ops;
- для платёжного адаптера — YooMoney Wallet API contract;
- для VPS — production deployment;
- для очередного обновления VPS — deployment cheatsheet;
- для реализации Tracker — Tracker API contract;
- для выбора следующей задачи — технический backlog.

Важный принцип: текущий MVP использует `activity`, JSON в `snake_case` и
реальную выплату через отдельный payout. Не расширять архитектуру без реальной
задачи.
