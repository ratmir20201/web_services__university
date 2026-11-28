# Задание 4, модули 12-15. Library Management API + PostgreSQL + JWT

Продолжение задания 3 (`adway/module_3`). API сохранил все маршруты и бизнес-правила, но теперь:

- данные хранятся в PostgreSQL (`database/sql` + драйвер `pgx` через `stdlib`, без ORM);
- выдача и возврат книги выполняются в транзакциях с блокировкой строк;
- есть регистрация, вход по JWT (HS256) и роли `USER` / `ADMIN`;
- маршруты разделены на публичные и защищённые, права проверяет middleware.

## Быстрый запуск

1. Установить PostgreSQL 14+ и создать пользователя и базы:

   ```sql
   CREATE ROLE library LOGIN PASSWORD 'ваш-пароль';
   CREATE DATABASE library OWNER library ENCODING 'UTF8';
   CREATE DATABASE library_test OWNER library ENCODING 'UTF8';
   ```

2. Скопировать `.env.example` в `.env` и вписать `DB_PASSWORD` и `JWT_SECRET` (случайная строка от 32 символов). Файл `.env` в git не попадает.

3. Создать таблицы. Сервер сам применяет `migrations/001_init.sql` при старте (скрипт идемпотентный, `CREATE TABLE IF NOT EXISTS`). Вручную:

   ```bash
   psql -h localhost -U library -d library -f migrations/001_init.sql
   ```

4. Запустить сервер:

   ```bash
   go run ./cmd/server
   ```

   В логе появится `PostgreSQL подключён: localhost:5432/library` и `Library Management API запущен на http://localhost:8080`.

5. Создать администратора. Через API регистрация всегда даёт роль `USER`, роль `ADMIN` выдаёт только SQL-скрипт:

   ```bash
   curl -X POST http://localhost:8080/api/auth/register -H "Content-Type: application/json" \
     -d '{"username":"admin","email":"admin@example.com","password":"Adm1nPass!"}'
   psql -h localhost -U library -d library -v username=admin -f migrations/002_make_admin.sql
   ```

6. Получить JWT и вызвать защищённый API:

   ```bash
   curl -X POST http://localhost:8080/api/auth/login -H "Content-Type: application/json" \
     -d '{"username":"admin","password":"Adm1nPass!"}'
   # из ответа взять result.accessToken
   curl http://localhost:8080/api/statistics -H "Authorization: Bearer <accessToken>"
   ```

   Войти можно по `email` или по `username`. Токен живёт `JWT_TTL_MINUTES` минут (по умолчанию 60) и содержит id пользователя (`sub`), роль (`role`) и срок действия (`exp`).

Проверки:

```bash
go build ./...
go vet ./...
go test ./...
```

Интеграционные тесты подключаются к базе `TEST_DB_NAME` (по умолчанию `library_test`) с теми же `DB_*` из `.env` и очищают её таблицы. Имя базы обязано оканчиваться на `_test`, иначе тесты остановятся и не тронут рабочую базу. Если PostgreSQL недоступен, интеграционные тесты пропускаются, остальные выполняются.

## Переменные окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `HTTP_PORT` | `8080` | порт HTTP-сервера |
| `DB_HOST`, `DB_PORT` | `localhost`, `5432` | адрес PostgreSQL |
| `DB_USER`, `DB_PASSWORD` | `library`, — | учётные данные БД (пароль обязателен) |
| `DB_NAME` | `library` | рабочая база |
| `DB_SSLMODE` | `disable` | режим SSL |
| `TEST_DB_NAME` | `library_test` | база для интеграционных тестов |
| `JWT_SECRET` | — | ключ подписи JWT, не короче 32 символов (обязателен) |
| `JWT_TTL_MINUTES` | `60` | срок жизни токена |

Переменные читаются из окружения. Если рядом есть файл `.env`, недостающие значения берутся из него, уже заданные в окружении имеют приоритет.

## Архитектура

```
module_4/
├── cmd/server/main.go          конфигурация, подключение к БД, миграция, HTTP-сервер, graceful shutdown
├── migrations/
│   ├── 001_init.sql            таблицы, ключи, ограничения, индексы
│   ├── 002_make_admin.sql      назначение роли ADMIN существующему пользователю
│   └── migrations.go           встраивает 001_init.sql в бинарник (go:embed)
├── internal/
│   ├── config/                 чтение переменных окружения и .env
│   ├── database/postgres.go    DSN, пул соединений, Ping, Migrate, распознавание недоступности БД
│   ├── models/                 Book, Reader, Loan, User, входные DTO, статистика
│   ├── repository/             все SQL-запросы (book, reader, loan, user)
│   ├── services/               бизнес-правила, транзакции, bcrypt, health
│   ├── auth/token.go           выпуск и проверка JWT
│   ├── handlers/               HTTP-обработчики: разбор JSON, path и query, вызов сервисов
│   ├── middleware/             logging, recover, authentication (JWT), authorization (роли)
│   ├── response/response.go    единый формат ответа и централизованная обработка ошибок
│   ├── apperr/                 тип ошибки со статусом и кодом
│   ├── router/router.go        публичные и защищённые маршруты, 404 и 405
│   └── integration/            интеграционные тесты с PostgreSQL
├── .env.example
├── go.mod
└── README.md
```

Слои: `handlers` → `services` → `repository` → PostgreSQL. Обработчики не выполняют SQL, они вызывают сервисы. Сервисы проверяют правила и управляют транзакциями, а запросы выполняет `repository`. Методы репозиториев принимают интерфейс `DBTX`, которому соответствуют и `*sql.DB`, и `*sql.Tx`, поэтому один и тот же запрос работает и внутри транзакции, и вне её.

## База данных

| Таблица | Поля | Ограничения |
|---|---|---|
| `books` | id, title, author, year, genre, total_copies, available_copies | PK; NOT NULL; CHECK: непустые строки, `year` 1–2100, `total_copies > 0`, `0 <= available_copies <= total_copies` |
| `readers` | id, first_name, last_name, email, age, is_active | PK; UNIQUE(email); CHECK `age` 6–120 |
| `loans` | id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned | PK; FK на `books` и `readers`; CHECK `due_date > borrowed_at`; CHECK согласованности `is_returned` и `returned_at` |
| `users` | id, username, email, password_hash, role, created_at | PK; UNIQUE(username), UNIQUE(email); CHECK `role IN ('USER','ADMIN')` |

Индексы: `loans(book_id)` и частичный `loans(reader_id) WHERE NOT is_returned` для подсчёта активных выдач.

- **Параметризованные запросы.** Все значения передаются как `$1, $2, ...`. Строка запроса собирается только из констант: даже динамический фильтр поиска (`BuildBookFilter`) добавляет условия с плейсхолдерами. Символы `%` и `_` в поисковой строке экранируются (`LikePattern`), поэтому `%` ищется буквально.
- **context.Context.** Каждая операция сервиса выполняется с таймаутом 5 секунд (`database.QueryTimeout`) поверх контекста запроса. Если клиент отключился, запрос к БД отменяется.
- **Ошибки БД.** Нарушение UNIQUE превращается в 409 (`EMAIL_ALREADY_EXISTS`, `USERNAME_ALREADY_EXISTS`). Потеря соединения или таймаут дают 503 `DB_UNAVAILABLE`. Прочие ошибки дают 500 без деталей: детали пишутся только в лог сервера.

## Транзакции

`LoanService.Borrow` выполняет всё в одной транзакции:

1. `SELECT ... FROM books WHERE id = $1 FOR UPDATE` — книга, 404 если нет;
2. `SELECT ... FROM readers WHERE id = $1 FOR UPDATE` — читатель, 404 если нет, 409 если неактивен;
3. подсчёт активных выдач читателя, 409 если уже 5 (`MaxActiveLoans`);
4. проверка `AvailableCopies > 0`, 409 `BOOK_NOT_AVAILABLE`;
5. `UPDATE books SET available_copies = ...`;
6. `INSERT INTO loans ...`;
7. `COMMIT`. При любой ошибке на любом шаге выполняется `ROLLBACK`, и база остаётся как была.

`FOR UPDATE` блокирует строку книги до конца транзакции. Поэтому одновременные запросы на одну книгу выполняются по очереди: второй увидит уже уменьшенный остаток. Блокировка строки читателя так же не даёт обойти лимит в 5 выдач параллельными запросами. Дополнительная страховка — `CHECK (available_copies BETWEEN 0 AND total_copies)` на уровне базы.

`LoanService.Return` в транзакции блокирует выдачу (`FOR UPDATE`), отклоняет повторный возврат (409), отмечает возврат и увеличивает остаток книги. Обновление и удаление книг и читателей тоже идут в транзакциях с блокировкой строки: нельзя уменьшить `totalCopies` ниже числа выданных экземпляров и нельзя удалить запись с активными выдачами. Статистика считается в транзакции `REPEATABLE READ READ ONLY`, чтобы все числа были из одного снимка данных.

## Безопасность

- Пароли хранятся только как bcrypt-хеш (`golang.org/x/crypto/bcrypt`, стоимость по умолчанию). Поле `passwordHash` никогда не попадает в JSON (`json:"-"`).
- При входе ответ одинаковый (401 `INVALID_CREDENTIALS`) для неизвестного пользователя и для неверного пароля. Для неизвестного пользователя bcrypt тоже вызывается, чтобы время ответа не выдавало, существует ли логин.
- JWT подписывается HS256 ключом из `JWT_SECRET`. При проверке принимается только HS256 (токены с `alg=none` и чужими алгоритмами отклоняются), обязательны `exp` и `iss`.
- Без токена или с неверным токеном ответ 401 (`MISSING_TOKEN`, `INVALID_TOKEN`, `TOKEN_EXPIRED`) с заголовком `WWW-Authenticate`. С токеном без нужной роли — 403 `FORBIDDEN`.
- `/api/health/db` отвечает только `{"database":"up"}` или 503, без адреса, имени базы и пользователя.
- Тело запроса ограничено 1 МБ, должно быть в UTF-8 (иначе 400 `INVALID_ENCODING`) и содержать ровно один JSON-объект без лишних полей.
- `middleware.Recover` превращает панику в 500, сервер продолжает работать.

## Endpoints (24)

| № | Метод | Endpoint | Доступ | Описание |
|---|---|---|---|---|
| 1 | GET | /api/health | публичный | сервер работает |
| 2 | GET | /api/health/db | публичный | соединение с PostgreSQL |
| 3 | POST | /api/auth/register | публичный | регистрация (роль USER) |
| 4 | POST | /api/auth/login | публичный | вход, выдаёт JWT |
| 5 | GET | /api/auth/me | USER, ADMIN | текущий пользователь |
| 6 | GET | /api/books | USER, ADMIN | все книги |
| 7 | GET | /api/books/{id} | USER, ADMIN | книга по id |
| 8 | GET | /api/books/search?title=&author=&genre=&year= | USER, ADMIN | фильтрация книг |
| 9 | POST | /api/books | ADMIN | добавить книгу |
| 10 | PUT | /api/books/{id} | ADMIN | обновить книгу |
| 11 | DELETE | /api/books/{id} | ADMIN | удалить книгу |
| 12 | GET | /api/readers?name= | ADMIN | читатели, поиск по имени |
| 13 | GET | /api/readers/{id} | ADMIN | читатель по id |
| 14 | POST | /api/readers | ADMIN | зарегистрировать читателя |
| 15 | PUT | /api/readers/{id} | ADMIN | обновить читателя |
| 16 | DELETE | /api/readers/{id} | ADMIN | удалить читателя |
| 17 | GET | /api/readers/{id}/loans | ADMIN | история выдач |
| 18 | GET | /api/loans | ADMIN | все выдачи |
| 19 | GET | /api/loans/{id} | ADMIN | выдача по id |
| 20 | POST | /api/loans | ADMIN | выдать книгу (транзакция) |
| 21 | PUT | /api/loans/{id}/return | ADMIN | вернуть книгу (транзакция) |
| 22 | GET | /api/loans/active | ADMIN | активные выдачи |
| 23 | GET | /api/statistics | ADMIN | статистика из PostgreSQL |

Плюс поиск читателей `GET /api/readers?name=...`, который считался отдельным endpoint в задании 3: итого 24. Неизвестный маршрут возвращает 404 `ROUTE_NOT_FOUND`, неподдерживаемый метод — 405 `METHOD_NOT_ALLOWED` с заголовком `Allow`.

Маршруты регистрируются в `internal/router/router.go` тремя группами: публичные (`mux.HandleFunc`), для любой роли (`anyUser(...)`) и только для администратора (`admin(...)`). Обёртки — это цепочка `Authenticate` → `RequireRole`, а весь `mux` дополнительно обёрнут в `Recover(Logging(...))`.

## Формат ответа

Сохранён из задания 3:

```json
{ "statusCode": 200, "isSuccess": true, "result": {}, "errorCode": null, "errorMessage": null }
```

Новые коды: 401 (`MISSING_TOKEN`, `INVALID_TOKEN`, `TOKEN_EXPIRED`, `INVALID_CREDENTIALS`), 403 (`FORBIDDEN`), 503 (`DB_UNAVAILABLE`), 409 `USERNAME_ALREADY_EXISTS`, 400 `INVALID_ENCODING`. Остальные коды из задания 3 не изменились.

## Тесты

`go test ./...` — 19 тестов:

| Пакет | Тест | Что проверяет |
|---|---|---|
| `router` (httptest) | `TestHealthIsPublic` | `/api/health` без токена → 200 |
| `router` (httptest) | `TestHealthDBReports503WithoutSecrets` | БД недоступна → 503, в ответе нет реквизитов |
| `router` (httptest) | `TestProtectedRouteRequiresValidToken` | без токена, мусорный и просроченный JWT → 401 |
| `router` (httptest) | `TestUserRoleCannotModify` | USER на POST/PUT/DELETE книг, readers, loans, statistics → 403 |
| `router` (httptest) | `TestUnknownRouteAndMethod` | 404 и 405 с `Allow` |
| `router` (httptest) | `TestDatabaseOutageReturns503` | запрос к данным при недоступной БД → 503 |
| `auth` | `TestTokenContainsUserIDRoleAndExpiry` | JWT содержит id, роль и срок |
| `auth` | `TestExpiredTokenRejected` | просроченный токен отклоняется |
| `auth` | `TestForgedTokensRejected` | чужой ключ, `alg=none`, мусор → отклонены |
| `services` | `TestCopiesAndAvailability` | `takeCopy`, `returnCopy`, процент доступности |
| `services` | `TestPasswordHashingAndValidation` | bcrypt-хеш и валидация регистрации |
| `services` | `TestSearchFilterIsParameterized` | фильтр поиска строится только из плейсхолдеров |
| `integration` (PostgreSQL) | `TestBookCRUDPersistsAfterReconnect` | CRUD книги, данные на месте после переподключения |
| `integration` (PostgreSQL) | `TestUniqueEmailAndForeignKeyRules` | UNIQUE email, внешний ключ, CHECK остатка |
| `integration` (PostgreSQL) | `TestBorrowRollsBackWhenLoanInsertFails` | ошибка INSERT в `loans` → ROLLBACK, остаток не изменился |
| `integration` (PostgreSQL) | `TestConcurrentBorrowOfLastCopy` | 10 горутин на последний экземпляр → ровно 1 выдача |
| `integration` (PostgreSQL) | `TestBusinessRulesAndStatistics` | неактивный читатель, лимит 5, запреты удаления, повторный возврат, статистика |
| `integration` (PostgreSQL) | `TestSQLInjectionIsHarmless` | `' OR 1=1 --`, `DROP TABLE`, `%` не ломают поиск |
| `integration` (httptest + PostgreSQL) | `TestHTTPAuthFlowWithRoles` | регистрация, 409 email, 401 пароль, bcrypt в БД, USER 200/403, ADMIN 201, `/me` без хеша |

## Результаты 20 сценариев

Выполнены через curl на запущенном сервере с чистой базой `library` (скрипт сам перезапускает сервер в сценарии 15). Токены в ответах сокращены.

### 1. Проверка работоспособности сервера

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/health"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "status": "ok",
    "time": "2026-11-28T05:11:45Z"
  },
  "errorCode": null,
  "errorMessage": null
}
```

### 2. Проверка подключения к PostgreSQL

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/health/db"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "database": "up"
  },
  "errorCode": null,
  "errorMessage": null
}
```

### 3. Регистрация нового пользователя

Ожидается **201**, получено **201** ✅

```bash
curl -X POST "http://localhost:8080/api/auth/register" -H "Content-Type: application/json" -d '{"username":"ratmir","email":"ratmir@example.com","password":"Passw0rd!"}'
```

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 1,
    "username": "ratmir",
    "email": "ratmir@example.com",
    "role": "USER",
    "createdAt": "2026-11-28T10:11:45.563641+05:00"
  },
  "errorCode": null,
  "errorMessage": null
}
```

### 4. Повторная регистрация Email

Ожидается **409**, получено **409** ✅

```bash
curl -X POST "http://localhost:8080/api/auth/register" -H "Content-Type: application/json" -d '{"username":"ratmir2","email":"RATMIR@example.com","password":"Passw0rd!"}'
```

```json
{
  "statusCode": 409,
  "isSuccess": false,
  "result": null,
  "errorCode": "EMAIL_ALREADY_EXISTS",
  "errorMessage": "Пользователь с таким email уже зарегистрирован"
}
```

### 5. Авторизация с корректными данными

Ожидается **200**, получено **200** ✅

```bash
curl -X POST "http://localhost:8080/api/auth/login" -H "Content-Type: application/json" -d '{"email":"ratmir@example.com","password":"Passw0rd!"}'
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "accessToken": "eyJhbGciOiJIUzI1NiIsInR5…",
    "tokenType": "Bearer",
    "expiresAt": "2026-11-28T11:11:45.9677324+05:00",
    "user": {
      "id": 1,
      "username": "ratmir",
      "email": "ratmir@example.com",
      "role": "USER",
      "createdAt": "2026-11-28T10:11:45.563641+05:00"
    }
  },
  "errorCode": null,
  "errorMessage": null
}
```

Токен сокращён. Полный токен сохраняется в переменную: `USER_TOKEN=<accessToken>`.

### 6. Авторизация с неверным паролем

Ожидается **401**, получено **401** ✅

```bash
curl -X POST "http://localhost:8080/api/auth/login" -H "Content-Type: application/json" -d '{"email":"ratmir@example.com","password":"wrong-password"}'
```

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "INVALID_CREDENTIALS",
  "errorMessage": "Неверный логин или пароль"
}
```

### 7. Обращение к защищённому API без токена

Ожидается **401**, получено **401** ✅

```bash
curl -X GET "http://localhost:8080/api/books"
```

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "MISSING_TOKEN",
  "errorMessage": "Требуется заголовок Authorization: Bearer \u003ctoken\u003e"
}
```

### 8. Обращение с некорректным JWT

Ожидается **401**, получено **401** ✅

```bash
curl -X GET "http://localhost:8080/api/books" -H "Authorization: Bearer $BAD_TOKEN"
```

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "INVALID_TOKEN",
  "errorMessage": "Недействительный токен"
}
```

### 9. Обращение с просроченным JWT

Токен подписан правильным ключом, но поле `exp` на час в прошлом.

Ожидается **401**, получено **401** ✅

```bash
curl -X GET "http://localhost:8080/api/books" -H "Authorization: Bearer $EXPIRED_TOKEN"
```

```json
{
  "statusCode": 401,
  "isSuccess": false,
  "result": null,
  "errorCode": "TOKEN_EXPIRED",
  "errorMessage": "Срок действия токена истёк"
}
```

### 10. Получение списка книг с ролью USER

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/books" -H "Authorization: Bearer $USER_TOKEN"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [],
  "errorCode": null,
  "errorMessage": null
}
```

### 11. Попытка создания книги с ролью USER

Ожидается **403**, получено **403** ✅

```bash
curl -X POST "http://localhost:8080/api/books" -H "Authorization: Bearer $USER_TOKEN" -H "Content-Type: application/json" -d '{"title":"Чистый код","author":"Robert Martin","year":2008,"genre":"IT","totalCopies":2}'
```

```json
{
  "statusCode": 403,
  "isSuccess": false,
  "result": null,
  "errorCode": "FORBIDDEN",
  "errorMessage": "Недостаточно прав для этой операции"
}
```

### 12. Создание книги с ролью ADMIN

Подготовка: зарегистрирован пользователь `admin` и выполнен `psql -U library -d library -v username=admin -f migrations/002_make_admin.sql` (результат: `3|admin|admin@example.com|ADMIN`), затем `POST /api/auth/login` с `{"username":"admin","password":"..."}`, токен в `ADMIN_TOKEN`.

Ожидается **201**, получено **201** ✅

```bash
curl -X POST "http://localhost:8080/api/books" -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" -d '{"title":"Чистый код","author":"Robert Martin","year":2008,"genre":"IT","totalCopies":2}'
```

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 1,
    "title": "Чистый код",
    "author": "Robert Martin",
    "year": 2008,
    "genre": "IT",
    "totalCopies": 2,
    "availableCopies": 2
  },
  "errorCode": null,
  "errorMessage": null
}
```

### 13. Получение книги из PostgreSQL

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/books/1" -H "Authorization: Bearer $USER_TOKEN"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 1,
    "title": "Чистый код",
    "author": "Robert Martin",
    "year": 2008,
    "genre": "IT",
    "totalCopies": 2,
    "availableCopies": 2
  },
  "errorCode": null,
  "errorMessage": null
}
```

Строка в таблице: `1|Чистый код|2|2` (вывод `psql`: id|title|total_copies|available_copies).

### 14. Обновление и удаление книги

Ожидается **200**, получено **200** ✅

```bash
curl -X PUT "http://localhost:8080/api/books/1" -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" -d '{"title":"Чистый код (2-е изд.)","author":"Robert Martin","year":2009,"genre":"IT","totalCopies":3}'
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "id": 1,
    "title": "Чистый код (2-е изд.)",
    "author": "Robert Martin",
    "year": 2009,
    "genre": "IT",
    "totalCopies": 3,
    "availableCopies": 3
  },
  "errorCode": null,
  "errorMessage": null
}
```

Для удаления создана книга id = 2.

Ожидается **200**, получено **200** ✅

```bash
curl -X DELETE "http://localhost:8080/api/books/2" -H "Authorization: Bearer $ADMIN_TOKEN"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "deletedId": 2
  },
  "errorCode": null,
  "errorMessage": null
}
```

### 15. Сохранность данных после перезапуска

Сервер остановлен и запущен заново (`go run ./cmd/server`). Тот же токен действует, книга 1 на месте:

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/books" -H "Authorization: Bearer $ADMIN_TOKEN"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [
    {
      "id": 1,
      "title": "Чистый код (2-е изд.)",
      "author": "Robert Martin",
      "year": 2009,
      "genre": "IT",
      "totalCopies": 3,
      "availableCopies": 3
    }
  ],
  "errorCode": null,
  "errorMessage": null
}
```

### 16. Выдача книги с использованием транзакции

Подготовка: создан читатель id = 1. До выдачи `available_copies` книги 1 = 3.

Ожидается **201**, получено **201** ✅

```bash
curl -X POST "http://localhost:8080/api/loans" -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" -d '{"bookId":1,"readerId":1,"days":14}'
```

```json
{
  "statusCode": 201,
  "isSuccess": true,
  "result": {
    "id": 1,
    "bookId": 1,
    "readerId": 1,
    "borrowedAt": "2026-11-28T05:11:50.164997Z",
    "dueDate": "2026-12-12T05:11:50.164997Z",
    "returnedAt": null,
    "isReturned": false
  },
  "errorCode": null,
  "errorMessage": null
}
```

После выдачи `available_copies` = 2, строк в `loans` = 1. Проверки книги, читателя, лимита, уменьшение остатка и INSERT в `loans` выполнены в одной транзакции (`LoanService.Borrow`).

### 17. Ошибка выдачи и проверка ROLLBACK

Чтобы ошибка случилась уже после `UPDATE books SET available_copies = ...`, на таблицу `loans` временно повешен триггер, который отклоняет INSERT. До запроса: `available_copies` = 2, строк в `loans` = 1.

Ожидается **500**, получено **500** ✅

```bash
curl -X POST "http://localhost:8080/api/loans" -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" -d '{"bookId":1,"readerId":1}'
```

```json
{
  "statusCode": 500,
  "isSuccess": false,
  "result": null,
  "errorCode": "INTERNAL_ERROR",
  "errorMessage": "Внутренняя ошибка сервера"
}
```

После запроса: `available_copies` = 2, строк в `loans` = 1. Данные не изменились ✅, уменьшение остатка отменено через ROLLBACK. Триггер удалён.

### 18. Одновременная выдача последнего экземпляра

Книга id = 3 с одним экземпляром, 10 разных читателей. 10 запросов `POST /api/loans` отправлены одновременно (curl в фоне):

```bash
for i in 2 3 4 5 6 7 8 9 10 11; do
  curl -s -o /dev/null -w '%{http_code} ' -X POST "http://localhost:8080/api/loans" -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" -d "{\"bookId\":3,\"readerId\":$i}" &
done; wait
```

Результат: 201 — 1, 409 `BOOK_NOT_AVAILABLE` — 9. В базе `available_copies` = 0, выдач этой книги = 1. Только одна успешная выдача ✅

### 19. Попытка SQL-инъекции через параметры

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/books/search?author=%27%20OR%201%3D1%20--" -H "Authorization: Bearer $USER_TOKEN"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [],
  "errorCode": null,
  "errorMessage": null
}
```

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/books/search?title=%27%3B%20DROP%20TABLE%20books%3B%20--" -H "Authorization: Bearer $USER_TOKEN"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": [],
  "errorCode": null,
  "errorMessage": null
}
```

Ожидается **400**, получено **400** ✅

```bash
curl -X GET "http://localhost:8080/api/books/1%20OR%201=1" -H "Authorization: Bearer $USER_TOKEN"
```

```json
{
  "statusCode": 400,
  "isSuccess": false,
  "result": null,
  "errorCode": "INVALID_ID",
  "errorMessage": "id должен быть положительным целым числом"
}
```

Значения передаются в SQL только как параметры `$1, $2`, поэтому `' OR 1=1 --` ищется как обычный текст и ничего не находит. Таблица на месте: книг в `books` = 2.

### 20. Получение статистики из PostgreSQL

Подготовка: для проверки просрочки у выдачи id = 1 срок возврата сдвинут на 6 дней в прошлое. Ожидается: книг 2, экземпляров 4, доступно 2 (50%), читателей 11, активных выдач 2, просроченных 1.

Ожидается **200**, получено **200** ✅

```bash
curl -X GET "http://localhost:8080/api/statistics" -H "Authorization: Bearer $ADMIN_TOKEN"
```

```json
{
  "statusCode": 200,
  "isSuccess": true,
  "result": {
    "totalBooks": 2,
    "totalCopies": 4,
    "availableCopies": 2,
    "availabilityPercent": 50,
    "totalReaders": 11,
    "activeLoans": 2,
    "overdueLoans": 1,
    "topBooks": [
      {
        "bookId": 1,
        "title": "Чистый код (2-е изд.)",
        "loans": 1
      },
      {
        "bookId": 3,
        "title": "Последний экземпляр",
        "loans": 1
      }
    ],
    "loansByMonth": [
      {
        "month": "Январь",
        "loans": 0
      },
      {
        "month": "Февраль",
        "loans": 0
      },
      {
        "month": "Март",
        "loans": 0
      },
      {
        "month": "Апрель",
        "loans": 0
      },
      {
        "month": "Май",
        "loans": 0
      },
      {
        "month": "Июнь",
        "loans": 0
      },
      {
        "month": "Июль",
        "loans": 0
      },
      {
        "month": "Август",
        "loans": 0
      },
      {
        "month": "Сентябрь",
        "loans": 0
      },
      {
        "month": "Октябрь",
        "loans": 0
      },
      {
        "month": "Ноябрь",
        "loans": 2
      },
      {
        "month": "Декабрь",
        "loans": 0
      }
    ]
  },
  "errorCode": null,
  "errorMessage": null
}
```

