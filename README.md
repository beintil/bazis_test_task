## Архитектура

Чистая модульная структура (`handler → service → repository`)

```
cmd/app                 — точка входа, wiring, graceful shutdown
internal/
  config                — конфиг (YAML + ENV)
  domain                — доменные модели и бизнес-типы
  modules/
    auth                — регистрация / логин (JWT)
    team                — команды, приглашения, аналитика
    task                — задачи, история, комментарии
  shared/
    database/mysql      — пул соединений, транзакции, миграции
    database/redis      — клиент Redis
    middleware          — auth, CORS, panic recovery, rate limit, access log
    metrics             — Prometheus middleware + /metrics
    response, *_error   — единый формат ответов и ошибок
  tests                 — интеграционные тесты (testcontainers)
migrations              — SQL-миграции (goose), встроены через embed
models                  — сгенерированные swagger-модели
pkg/                    — jwt, password, validator, logger, email-клиент (mock + circuit breaker)
```

## Схема БД (10 связей)

`users`, `teams`, `team_members` (M:N + роль `owner/admin/member`), `tasks`,
`task_history` (аудит), `task_comments`. Внешние ключи:

```
teams.created_by → users.id        team_members.user_id → users.id
team_members.team_id → teams.id     tasks.assignee_id → users.id
tasks.team_id → teams.id            tasks.created_by → users.id
task_history.task_id → tasks.id     task_history.changed_by → users.id
task_comments.task_id → tasks.id    task_comments.user_id → users.id
```

Индексы под основные сценарии - см. [migrations/00001_init.sql](migrations/00001_init.sql):
`tasks(team_id, status)`, `tasks(team_id, status, created_at)`, `tasks(assignee_id)`,
`task_history(task_id, changed_at)`, `team_members(user_id)` и др.

## Запуск

### Docker Compose

```bash
docker compose up --build
```

Поднимет MySQL, Redis и приложение (миграции применяются автоматически на старте)
API доступно на `http://localhost:8080`, Swagger UI — `http://localhost:8080/swagger`

### Локально

```bash
cp .env.example .env         
docker compose up -d mysql redis
make run                       # go run ./cmd/app --config=configs/local.yaml
```

### Генерация моделей из swagger

```bash
make generate-models           # скачивает go-swagger и генерирует в models/
```

### Миграции вручную

```bash
make migrate.up                # требует установленного goose
```

## Эндпоинты (base `/api`)

| Метод | Путь | Описание |
|------|------|----------|
| POST | `/api/v1/register` | Регистрация |
| POST | `/api/v1/login` | Аутентификация (JWT) |
| POST | `/api/v1/teams` | Создать команду (стать owner) |
| GET  | `/api/v1/teams` | Команды пользователя |
| POST | `/api/v1/teams/{id}/invite` | Пригласить (owner/admin) |
| GET  | `/api/v1/teams/stats` | Аналитика «а»: участники + done за 7 дней |
| GET  | `/api/v1/teams/top-creators` | Аналитика «б»: топ-3 создателя в команде за месяц |
| POST | `/api/v1/tasks` | Создать задачу (член команды) |
| GET  | `/api/v1/tasks?team_id=&status=&assignee_id=&limit=&offset=` | Список с фильтрацией и пагинацией |
| PUT  | `/api/v1/tasks/{id}` | Обновить задачу (проверка прав + аудит) |
| GET  | `/api/v1/tasks/{id}/history` | История изменений |
| GET/POST | `/api/v1/tasks/{id}/comments` | Комментарии |
| GET  | `/api/v1/tasks/invalid-assignees` | Аналитика «в»: assignee не в команде |
| GET  | `/health`, `/metrics`, `/swagger` | Служебные |

Авторизация: заголовок `Authorization: Bearer <access_token>`.

### Пример

```bash
TOKEN=$(curl -s localhost:8080/api/v1/register -d '{"email":"a@b.com","password":"Password1!","name":"Ann"}' | jq -r .access_token)
curl -s localhost:8080/api/v1/teams -H "Authorization: Bearer $TOKEN" -d '{"name":"Alpha"}'
```

## Тесты

```bash
make test.unit     # unit-тесты (без Docker)
make test          # все тесты, включая интеграционные (нужен Docker для testcontainers)
```

Интеграционные тесты автоматически пропускаются с флагом `-short`
