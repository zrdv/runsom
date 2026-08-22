# Получение токена ЮMoney

`yoomoney-token` — одноразовая интерактивная утилита для выпуска access token кошелька StorageWallet. Она не запускается вместе с Backend и не выполняет переводы.

## Регистрация приложения

На странице регистрации приложения ЮMoney укажите:

```text
Название: StorageWallet
Адрес сайта: https://terminalka.org
Redirect URI: https://terminalka.org
Notification URI: оставить пустым
Проверять подлинность приложения (OAuth2 client_secret): включить
```

Специальный callback-маршрут не нужен. После подтверждения ЮMoney могут перенаправить браузер на несуществующую страницу. Утилите требуется полный URL из адресной строки, содержащий параметр `code`.

## Запуск

Из корня репозитория:

```bash
go run ./cmd/yoomoney-token
```

Значения по умолчанию:

```text
redirect-uri: https://terminalka.org
daily-limit: 5000 рублей
output: secrets/yoomoney_access_token
```

Утилита интерактивно запросит:

1. `client_id`;
2. номер единственного кошелька-получателя;
3. подтверждение итогового scope;
4. `client_secret` со скрытым вводом;
5. полный callback URL после авторизации в браузере.

Запрашиваемый scope имеет вид:

```text
account-info operation-history operation-details payment.to-account("НОМЕР_КОШЕЛЬКА").limit(1,5000)
```

После обмена authorization code утилита проверяет токен вызовом `account-info` и только затем сохраняет его. Каталог `secrets` получает права `0700`, файл токена — `0600`. `client_secret` не сохраняется.

Повторная OAuth-авторизация аннулирует ранее выданное разрешение. Поэтому существующий файл не перезаписывается без явного флага:

```bash
go run ./cmd/yoomoney-token -force
```

Другие параметры можно посмотреть через:

```bash
go run ./cmd/yoomoney-token -h
```
