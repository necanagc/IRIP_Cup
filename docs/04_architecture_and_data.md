# Артефакт 4. Архитектура и данные

> **Целевой объём по Положению:** 2 страницы (Приложение №3, критерий **Б4**)  
> **Ответственный (A/R):** Участник 3 (`Разраб. 2 (БД/API)`)  
> **Синхронизация:** `README.md`, `backend-go/internal/`, `docs/architecture.drawio`

---

## 1. Контекст и границы системы (C4 — Уровень 1)

```mermaid
flowchart LR
    Student["Студент<br/>(черновая проверка, загрузка работы в единый<br/>демо-топик и редактирование версий до дедлайна)"] --> System["«МИРЭА Нормоконтроль»<br/>(автономный веб-сервис: Web UI, Proxy, Go Core,<br/>Python ML, PostgreSQL, Redis 8, Local File Store)"]
    Teacher["Преподаватель<br/>(список студентов демо-топика, просмотр отчётов,<br/>скачивание .docx, комментарии)"] --> System
    Admin["Администратор<br/>(дашборд с общей сводной статистикой<br/>по сданным работам демо-топика)"] --> System
    System -. "Планируется на пилоте:<br/>точка входа, SSO, учебные группы,<br/>синхронизация топиков" .-> SDO["СДО / ЛКС РТУ МИРЭА<br/>(внешняя система вуза)"]
```

* **Внутри границы продукта:** автономный веб-сервис в составе `Frontend (React + TypeScript + Vite + Tailwind CSS)`, `Angie Reverse Proxy`, `Go Core Service` (`backend-go`), `Python ML Service` (`backend-python`), `PostgreSQL`, `Redis 8` (лицензия `RSALv2`), файловое хранилище `Local File Store` (`STORAGE_LOCAL_DIR`, Docker volume `uploads_data`).
* **Упрощение области сдачи в MVP:** в прототипе **учебные группы отсутствуют** — действует **один преднастроенный демонстрационный топик** (`Topic`) с общим дедлайном (`deadline_at`) и базовым эталоном ГОСТ 7.32 (`gost_7_32_base.yaml`). Студент загружает работу напрямую в этот топик, преподаватель видит список всех студентов и их работы в демо-топике, а администратор видит дашборд с общей сводной статистикой.
* **За границей системы (внешние системы):** СДО / ЛКС РТУ МИРЭА (в MVP сервис работает полностью автономно с локальной авторизацией на JWT + refresh-токенах и ролями; встраивание в СДО, SSO, учебные группы и синхронизация топиков отложены до пилота).
* **Внешние облачные сервисы и LLM API:** **не используются и не вызываются**; вся обработка текста и инференс ML-модели выполняются локально внутри контура сервиса.

---

## 2. Контейнеры и внутренняя архитектура `backend-go` (C4 — Уровень 2)

```mermaid
flowchart LR
    Front["Frontend (Web UI)<br/>React + TypeScript + Vite + Tailwind CSS<br/>Студент / Препод / Админ"] -- "HTTPS (REST /api/v1 + Polling)" --> Proxy["Angie Reverse Proxy<br/>HTTPS · TLS · Routing · лимит тела 25 МБ"]
    Proxy -- "HTTP" --> GoHTTP["transport/http (Gin)<br/>Handlers · Mappers · Middleware<br/>(JWT RS256 + Refresh Cookie / RBAC / OpenAPI / CORS / Logger / Recovery)"]

    subgraph GoCore["Go Core Service — Clean Architecture (backend-go/internal)"]
        App["app (Bootstrap & Wiring)<br/>старт сервиса · SQL upsert эталона ГОСТ"] -. "init" .-> Service
        App -. "load YAML" .-> Gost
        GoHTTP --> Service["service (Business Logic)<br/>auth (access + refresh) · submission · management<br/>Инварианты: проверка Topic.deadline_at до любой отправки/правки;<br/>повторная отправка → «Не оценена»; 409 при оценке старой версии"]
        Service <-- "[]byte <-> ParsedDocument" --> Docx["docx (OOXML Parser & Extractor)<br/>archive/zip + encoding/xml · in-memory<br/>LimitReader (DOCX_MAX_XML_MB=50 МБ) + лимит файлов (DOCX_MAX_ZIP_FILES=200)"]
        Service <-- "ParsedDocument <-> CheckReport" --> Gost["gost (Rule Engine & Loader)<br/>goccy/go-yaml · loader.go (GOST_PROFILES_DIR)<br/>алгоритмический нормоконтроль ГОСТ 7.32"]
        Service <--> FileRepo["repository/file_repository<br/>FileStorage (Local -> S3/MinIO-ready)"]
        Service <--> DBRepo["repository/db_repository<br/>storage/pool (pgxpool) · SQL-запросы"]
        Service <--> RedisRepo["repository/redis_repository<br/>storage/redis · enqueue AI / read TTL"]
        Worker["worker (AI Worker Pool)<br/>2–4 горутины (ML_WORKER_CONCURRENCY)<br/>пропуск устаревших version_id<br/>WHERE status='pending' (done/failed/unavailable)"] <-- "pop task / ephemeral chunks / write TTL" --> RedisRepo
        Worker <-- "check version / get storage_ref / save AI" --> DBRepo
        Worker -- "read .docx (submission)" --> FileRepo
        Worker -- "extract chunks" --> Docx
        Worker <-- "chunks / scores" --> GoGRPC["transport/grpc<br/>gRPC-клиент (protoc .proto) · синхронный вызов ML"]
    end

    FileRepo <-- ".docx I/O" --> FS[("Local File Store (MVP)<br/>STORAGE_LOCAL_DIR/{uuid}.docx<br/>(volume uploads_data · в БД ключ {uuid}.docx · S3/MinIO-ready)")]
    DBRepo <-- "SQL (pgx)" --> PG[("PostgreSQL<br/>users · refresh_tokens · topics · submissions<br/>submission_versions · check_reports · teacher_comments · gost_profiles")]
    RedisRepo <-- "Redis protocol" --> Redis[("Redis 8 (RSALv2)<br/>ai_queue · ephemeral:check:{check_id}<br/>ephemeral:chunks:{check_id} (TTL 15м)")]
    GoGRPC <-- "gRPC (синхронно:<br/>CheckText(chunks) -> AIResponse)" --> PySvc["Python ML Service (stateless AI)<br/>grpcio Server · ONNX Runtime (CPU)<br/>Стилометрия (эвристики)<br/>без доступа к Redis и БД"]
```

### Соответствие слоям `backend-go/internal` и `pkg`
* `app/` (`app.go`) — сборка зависимостей, запуск HTTP-сервера и AI Worker Pool, а также стартовая инициализация эталона ГОСТ.
* `config/` (`config.go`) — конфигурация через переменные окружения (`HTTP_SERVER_*`, `CORS_*`, `COOKIE_*`, `POSTGRES_*`, `REDIS_*`, `ARGON_*`, `JWT_*`, `DOCX_MAX_UPLOAD_MB`, `DOCX_MAX_XML_MB`, `DOCX_MAX_ZIP_FILES`, `GOST_PROFILES_DIR`, `STORAGE_LOCAL_DIR`, `ML_SERVICE_GRPC_ADDR`, `ML_GRPC_TIMEOUT`, `ML_WORKER_CONCURRENCY`, `LOGGER_*`).
* `domain/` (`domain.go`, `errors.go`) — доменные модели (`User`, `RefreshToken`, `ParsedDocument`, `CheckReport`, `Topic`, `Submission`, `SubmissionVersion`, `TeacherComment`, `GostProfile`) и ошибки бизнес-логики.
* `security/` (`hash.go`, `jwt.go`) — `Argon2id`-хеширование паролей (`ARGON_*`), хеширование refresh-токенов и выдача/валидация асимметричных JWT (`RS256`, ключи `JWT_PRIVATE_KEY_PATH` / `JWT_PUBLIC_KEY_PATH`): короткоживущий access-токен (`JWT_ACCESS_TOKEN_TTL=15m`) и refresh-токен (`JWT_REFRESH_TOKEN_TTL=720h`) в `HttpOnly` cookie (`COOKIE_NAME=refresh_token`, `COOKIE_PATH=/api/v1/auth`) с хранением и отзывом сессий в PostgreSQL (`refresh_tokens`), чтобы авторизация и обновление токенов оставались полностью работоспособными даже при сбое Redis.
* `service/` (`auth.go`, `submission.go`, `management.go`) — бизнес-логика авторизации (login / refresh / logout), черновых проверок, загрузки/версионирования работ в единый демо-топик, контроля дедлайна, комментирования преподавателем и расчёта общей сводной статистики для дашборда администратора (а также SQL upsert эталона ГОСТ при старте).
* `docx/` (`parser.go`, `styles.go`, `extractor.go`) и `gost/` (`loader.go`, `rules.go`, `checker.go`) — независимые модули: `service` передаёт `[]byte` в `docx` и получает `ParsedDocument` (с защитой от zip-bomb через **суммарный `LimitReader` на `DOCX_MAX_XML_MB=50` МБ на все распакованные XML-данные архива** и лимит числа файлов `DOCX_MAX_ZIP_FILES=200`), после чего передаёт `ParsedDocument` в `gost` для проверки по ГОСТ 7.32. Модуль `docx/extractor.go` также используется воркером для извлечения чанков текста официальных сдач.
* `repository/` (`db_repository.go`, `file_repository.go`, `redis_repository.go`) и `repository/storage/` (`pool.go`, `redis.go`) — доступ к PostgreSQL (`pgxpool`), локальному файловому хранилищу `STORAGE_LOCAL_DIR` (в Docker Compose — named volume `uploads_data`, смонтированный в `/app/data/uploads`; в БД хранится только ключ `storage_ref`) и очереди/кэшу Redis 8.
* `worker/` (`worker.go`) и `transport/grpc/` (`ml_client.go`) — пул горутин (`ML_WORKER_CONCURRENCY`), забирающий задачи из `REDIS_AI_QUEUE_KEY` (`ai_queue`) и синхронно вызывающий stateless `Python ML Service` по gRPC (`contracts/proto/ml.proto`, кодогенерация через `protoc`). `Python ML Service` работает исключительно как stateless AI-сервис и **не взаимодействует с Redis или PostgreSQL**.
* `transport/http/` (`router.go`, `handlers.go`, `mapper.go`, `middleware/`) и `gen/` (`openapi`, `proto`) — HTTP-транспорт Gin (`/api/v1/...`), middleware (`cors`, `jwt`, `rbac`, `openapi`, `logger`, `recovery`) и сгенерированные контракты.
* `pkg/logger/` (`logger.go`) — структурированное логирование (`uber-go/zap`).

### Загрузка эталона ГОСТ (`GostProfile` bootstrap)
В MVP пользовательский функционал пресетов через UI не реализуется, но на уровне `backend-go` заложена архитектурная база для подключения дополнительных профилей в будущем:
* `backend-go/internal/gost/loader.go` читает и валидирует `.yaml`-файлы из директории `GOST_PROFILES_DIR` (`./configs/gost_profiles`, в Docker Compose смонтирован read-only volume в `/app/configs/gost_profiles`);
* при каждом старте приложения (`backend-go/internal/app/app.go` → `backend-go/internal/service/management.go`) выполняется SQL upsert (`INSERT ... ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, department = EXCLUDED.department, yaml_rules = EXCLUDED.yaml_rules, updated_at = NOW()`), чтобы изменения в `gost_7_32_base.yaml` автоматически перезаписывали эталон в таблице `gost_profiles` PostgreSQL;
* единый демонстрационный топик (`Topic`) ссылается на базовый эталон (`code = 'gost_7_32_base'`), и этот же эталон используется для черновых самопроверок.

### Потоки ML-обработки: официальная сдача vs эфемерный черновик (Redis TTL и защита от IDOR)
`AI Worker Pool` обрабатывает два типа лёгких задач из очереди `ai_queue` (`REDIS_AI_QUEUE_KEY`) без перегрузки памяти Redis:

1. **Официальная сдача (`{type: "submission", submission_id, version_id}`):**
   * `service/submission.go` сохраняет `.docx` через `file_repository` (`STORAGE_LOCAL_DIR/{uuid}.docx`), записывает `Submission`, `SubmissionVersion` и `CheckReport` (`ml_status = 'queued'`) в PostgreSQL и отправляет в `ai_queue` только идентификаторы (`submission_id`, `version_id`) — текст документа в Redis не дублируется.
   * Если Redis недоступен уже на этапе постановки задачи, сервис не прерывает сдачу: сохраняет файл и ГОСТ-отчёт с `ml_status = 'unavailable'` и сразу устанавливает `Submission.status = 'checked'`.
   * Воркер `AI Worker Pool` забирает задачу, проверяет в `db_repository`, что `version_id` соответствует актуальному `MAX(version_num)` (устаревшие версии пропускаются), получает `storage_ref`, считывает `.docx` через `file_repository` и извлекает текстовые чанки через `docx/extractor.go` (с ограничением объёма извлечённого текста до 2 МБ).
   * После синхронного gRPC-вызова `Python ML Service` воркер записывает результат в `CheckReport`:
     * `ml_status = 'done'` — успешный расчёт;
     * `ml_status = 'unavailable'` — сетевая недоступность или таймаут gRPC (`ML_GRPC_TIMEOUT`) до `Python ML Service`;
     * `ml_status = 'failed'` — внутренняя ошибка обработки/инференса на стороне ML-сервиса.
   * При любом терминальном исходе (`done | failed | unavailable`) воркер переводит `Submission.status` в `checked` строго условно (`WHERE id = $1 AND status = 'pending'`). Такой подход предотвращает зависание polling и позволяет штатно дообработать отложенные сдачи после восстановления Redis/ML (файлы надёжно хранятся в `Local File Store`, а версии — в PostgreSQL).

2. **Эфемерная черновая самопроверка (`{type: "ephemeral", check_id}` — «Только ИИ» или «ГОСТ + ИИ»):**
   * Файл на диск не сохраняется и записи в PostgreSQL не создаются.
   * **Изоляция доступа (защита от IDOR):** `Go Core Service` генерирует UUID `check_id` и записывает в ключ `ephemeral:check:{check_id}` (TTL `REDIS_EPHEMERAL_CHECK_TTL=15m`) JSON-состояние, обязательно включающее `owner_user_id` (из JWT-клейма `sub`), `gost_status` (`passed | warnings | failed | skipped`), `gost_errors` (если ГОСТ включён), `ml_status` (`queued`) и пустой `ml_result`. При каждом запросе `GET /api/v1/checks/{check_id}` сервис сверяет `owner_user_id == jwt.user_id` — попытка открыть чужой `check_id` по прямой ссылке отклоняется с `403 Forbidden` (без обращения к БД).
   * **Передача текста без записи `.docx` на диск:** `service/submission.go` извлекает чанки текста в памяти (`docx/extractor.go`, до 2 МБ), кладёт их во временный ключ `ephemeral:chunks:{check_id}` (TTL `15m`) и ставит в `ai_queue` задачу `{type: "ephemeral", check_id}`.
   * **Недоступность Redis/ML при черновике:** если в режиме «ГОСТ + ИИ» недоступен Redis, API сразу возвращает готовый ГОСТ-отчёт с `ml_status = 'unavailable'` (без polling); если в режиме **«Только ИИ»** недоступен Redis или `Python ML Service`, API возвращает понятный ответ со статусом `unavailable` («Оценка ИИ временно недоступна»), без `500` и зависания интерфейса.
   * **Обработка, очистка и Polling:** воркер читает `ephemeral:chunks:{check_id}`, синхронно вызывает `Python ML Service`, обновляет `ephemeral:check:{check_id}` (сохраняя оставшийся TTL; при сетевом отказе/таймауте — `unavailable`, при ошибке инференса — `failed`) и сразу удаляет (`DEL`) `ephemeral:chunks:{check_id}`. Фронтенд опрашивает `GET /api/v1/checks/{check_id}` до терминального статуса ML; по истечении 15 минут ключ удаляется Redis, и API возвращает единый статус **`404 Not Found`** с предложением повторить черновую проверку.

---

## 3. Логическая модель данных (основные сущности)

```mermaid
erDiagram
    User ||--o{ RefreshToken : "имеет refresh-сессии (user_id)"
    GostProfile ||--o{ Topic : "привязан (gost_profile_id)"
    Topic ||--o{ Submission : "принимает работы (topic_id)"
    User ||--o{ Submission : "сдаёт (student_id)"
    User ||--o{ TeacherComment : "оставляет (teacher_id)"
    Submission ||--o{ SubmissionVersion : "имеет версии"
    Submission ||--o{ TeacherComment : "имеет комментарии"
    SubmissionVersion ||--o{ TeacherComment : "комментируется (submission_id, version_id)"
    SubmissionVersion ||--|| CheckReport : "имеет отчёт"

    User {
        uuid id PK
        string login UK
        string password_hash "Argon2id"
        enum role "student | teacher | admin"
        string display_name
        timestamp created_at
    }
    RefreshToken {
        uuid id PK
        uuid user_id FK
        string token_hash UK "SHA-256 от refresh_token"
        timestamp expires_at
        timestamp revoked_at "nullable"
        timestamp created_at
    }
    GostProfile {
        uuid id PK
        string code UK
        string name
        string department
        text yaml_rules
        timestamp updated_at
    }
    Topic {
        uuid id PK
        string title "в MVP: 1 преднастроенный демо-топик"
        uuid gost_profile_id FK
        timestamp deadline_at "NOT NULL"
        timestamp created_at
    }
    Submission {
        uuid id PK
        uuid student_id FK "UNIQUE(student_id, topic_id)"
        uuid topic_id FK "UNIQUE(student_id, topic_id)"
        enum status "pending | checked | evaluated"
        timestamp created_at
        timestamp updated_at
    }
    SubmissionVersion {
        uuid id PK
        uuid submission_id FK "UNIQUE(submission_id, version_num) & UNIQUE(submission_id, id)"
        int version_num "UNIQUE(submission_id, version_num)"
        string file_name
        enum file_format "docx"
        string storage_ref "{uuid}.docx (объектный ключ в STORAGE_LOCAL_DIR)"
        timestamp created_at
    }
    CheckReport {
        uuid id PK
        uuid version_id UK,FK
        enum gost_status "passed | warnings | failed"
        jsonb gost_errors_json "[{chapter, quote, rule_code, severity, message}]"
        enum ml_status "queued | done | failed | unavailable"
        float ai_probability_score "nullable (NULL при queued/failed/unavailable)"
        jsonb flagged_chunks_json "[{chapter, quote, ai_probability}]"
        timestamp created_at
        timestamp updated_at
    }
    TeacherComment {
        uuid id PK
        uuid submission_id FK "FK(submission_id, version_id) -> SubmissionVersion(submission_id, id)"
        uuid version_id FK "FK(submission_id, version_id) -> SubmissionVersion(submission_id, id)"
        uuid teacher_id FK
        text comment_text
        timestamp created_at
    }
```

### Ключевые ограничения целостности, жизненный цикл статусов и статистика
* **Единый демонстрационный топик (`Topic`) без учебных групп в MVP:**
  * В MVP таблицы учебных групп (`StudyGroup` / `GroupMember`) отсутствуют. В таблице `Topic` преднастроена **одна запись** (демонстрационный топик) с обязательным сроком сдачи `deadline_at NOT NULL` и ссылкой на базовый эталон `gost_7_32_base`.
  * Студент загружает работу напрямую в этот топик, преподаватель видит список всех студентов (`role = 'student'`) и их сдачи в демонстрационном топике, а администратор видит дашборд с общей сводной статистикой.
  * Изменение `Topic.deadline_at` через UI в MVP не предусмотрено (срок сдачи задаётся в seed/конфигурации).
* **Сессии с refresh-токенами (`RefreshToken`):**
  * При входе выдаётся короткоживущий access JWT (`RS256`, `15m`) и refresh-токен (`720h`) в `HttpOnly` cookie (`/api/v1/auth`). В таблице `refresh_tokens` хранится только криптографический хеш токена (`token_hash`) и срок действия (`expires_at`); при обновлении выполняется ротация (предыдущий токен помечается `revoked_at`), при выходе — отзыв сессии.
* **Отсутствие циклической ссылки `Submission <-> SubmissionVersion`:** поле `current_version_id` у `Submission` отсутствует. Актуальная версия работы всегда однозначно определяется максимальным `version_num` в `SubmissionVersion` (ограничение `UNIQUE(submission_id, version_num)` и индекс `(submission_id, version_num DESC)`).
* **Защита от дублей заявок:** ограничение `UNIQUE(student_id, topic_id)` в `Submission` гарантирует ровно одну карточку сдачи у студента в демонстрационном топике; при редактировании добавляется новая версия (`v1` → `v2`, ...) с сохранением истории.
* **Целостность комментариев (SQL-ограничение PostgreSQL) и защита от оценки устаревшей версии:**
  * В `SubmissionVersion` обязательно создаётся составное ограничение **`UNIQUE (submission_id, id)`**, на которое ссылается составной внешний ключ `TeacherComment`: `FOREIGN KEY (submission_id, version_id) REFERENCES submission_versions(submission_id, id)`. Это гарантирует валидность миграции в PostgreSQL и исключает расхождение между заявкой и версией.
  * При добавлении комментария `service/submission.go` проверяет, что `version_id` является **актуальной** (максимальной) версией данной `Submission`. Если студент успел загрузить более новую версию (`v2`), пока у преподавателя была открыта вкладка с `v1`, сервер возвращает **`409 Conflict`** («Загружена новая версия работы, обновите страницу»), не позволяя случайно перевести новую версию `v2` в статус `evaluated`.
  * Преподаватель **может** оставить комментарий к актуальной версии:
    * даже если ML-оценка ещё находится в очереди (`status = 'pending'`, `ml_status = 'queued'`) — статус работы сразу переходит в `evaluated`, а воркер после завершения ML дозапишет скор в `CheckReport`, не сбрасывая `evaluated`;
    * **после** истечения `Topic.deadline_at` — дедлайн ограничивает только загрузку и редактирование работы студентом;
    * повторно к уже оценённой актуальной версии — создаётся новая запись в `TeacherComment`, статус остаётся `evaluated`.
* **Объектные ключи файлов (`storage_ref`):** в `SubmissionVersion.storage_ref` хранится только объектный ключ `{uuid}.docx` без жёсткого префикса пути (`STORAGE_LOCAL_DIR` задаётся через переменную окружения), что обеспечивает перенос на S3/MinIO без миграции БД.
* **Значения `gost_status`, `ml_status` и nullability в `CheckReport`:**
  * `gost_status`:
    * `passed` — критических нарушений и предупреждений нет (строгое соответствие эталону ГОСТ 7.32);
    * `warnings` — критических нарушений нет, но есть некритические замечания;
    * `failed` — выявлены критические нарушения требований ГОСТ 7.32.
  * `ml_status`: в таблице `CheckReport` (официальные сдачи, где ML-оценка обязательна) допустимы значения `queued | done | failed | unavailable` *(статус `skipped` используется только в эфемерных черновых проверках Redis при режиме «Только ГОСТ»)*.
  * `ai_probability_score` допускает `NULL` (пока `ml_status` равен `queued`, `failed` или `unavailable`, чтобы `0.0` не путался с отсутствием оценки); поле `updated_at` фиксирует момент дозаписи ML-результата воркером. Поле `gost_errors_json` хранит массив нарушений `{chapter, quote, rule_code, severity, message}`, а `flagged_chunks_json` — массив фрагментов `{chapter, quote, ai_probability}`.
* **Маппинг статусов БД → UI, защита от гонок и жёсткий инвариант дедлайна:**
  * *Нет записи в `Submission`* (у пользователя с `role = 'student'`) → в UI **«Не сдана»**.
  * `pending` → в UI **«Не оценена»** *(в обработке ML)*: файл и ГОСТ-отчёт сохранены, ожидается результат из `ai_queue`.
  * `checked` → в UI **«Не оценена»** *(проверена)*: ГОСТ-отчёт готов, а ML-оценка завершена любым терминальным исходом (`ml_status IN ('done', 'failed', 'unavailable')`); работа ожидает проверки преподавателя.
  * `evaluated` → в UI **«Оценена»**: преподаватель оставил комментарий к актуальной версии работы.
  * **Защита от race condition (воркер ML vs преподаватель) и зависания в `pending`:** при любом терминальном исходе ML (`done`, `failed`, `unavailable`) воркер переводит `Submission.status` из `pending` в `checked` строго условно (`UPDATE submissions SET status = 'checked', updated_at = NOW() WHERE id = $1 AND status = 'pending'`). Это одновременно предотвращает вечный polling при ошибке/недоступности ML и не перезатирает статус `evaluated`, если преподаватель уже успел оценить работу.
  * **Жёсткий запрет загрузки и редактирования после дедлайна:** серверная проверка `Topic.deadline_at` выполняется **при любой операции загрузки и редактирования**. После истечения `Topic.deadline_at` работа **никак не может быть загружена или отредактирована** (`403 Forbidden`), **даже если ранее студент вообще не загружал работу**.
  * **Повторная отправка до дедлайна (включая сценарий недоступного Redis):** до истечения `Topic.deadline_at` студент может загрузить новую версию через **«Редактировать»** (в том числе после статуса `evaluated`), и статус работы автоматически сбрасывается обратно в **«Не оценена»** (`pending`, если задача поставлена в Redis, либо сразу `checked` с `ml_status = 'unavailable'`, если Redis недоступен в момент редактирования).
* **Формулы дашборда сводной статистики Администратора (с защитой от деления на ноль):**
  * Расчёт выполняется по демонстрационному топику строго по **сданным работам** (`Submission`), беря для каждого студента только его **актуальную (последнюю после редактирования) версию** (`MAX(version_num)`):
    * **% сдавших** = `(число студентов с записью Submission в демо-топике / общее число пользователей с role = 'student') × 100%`; при `0` студентов API возвращает `null` (в UI — «Нет данных»).
    * **% соответствия ГОСТ** = `(число сданных работ с gost_status = 'passed' / общее число сданных работ) × 100%` *(работы со статусами `warnings` и `failed` не засчитываются как строго соответствующие ГОСТ)*; при `0` сданных работ возвращается `null` («Нет данных»).
    * **средний % ИИ** = среднее арифметическое `ai_probability_score` (в %) по сданным работам с завершённой ML-оценкой (`ml_status = 'done'`); при `0` таких работ возвращается `null` («Нет данных»).
  * В MVP на дашборде отображается общая сводная статистика по демонстрационному топику (разрезы по учебным группам, потокам и преподавателям вынесены на этап пилота).

---

## 4. Персональные данные (ПДн) и разграничение доступа

* **Статус в прототипе и на демонстрации Чемпионата:** реальные персональные данные (ФИО студентов и преподавателей, реальные учебные группы и работы) **не обрабатываются и не хранятся**. В системе используются исключительно синтетические тестовые учётные записи и обезличенные тестовые `.docx`-документы.
* **Какие данные в боевом пилоте относятся к ПДн и где хранятся:**
  * учётные данные пользователей (`User.login`, `User.display_name`, `User.role`) и хеши refresh-сессий (`RefreshToken`) — хранятся в **PostgreSQL** (`users`, `refresh_tokens`);
  * файлы студенческих работ (`.docx`) — хранятся в файловом хранилище (`STORAGE_LOCAL_DIR/{uuid}.docx`, Docker volume `uploads_data`, на пилоте — S3/MinIO внутри контура вуза), а в PostgreSQL сохраняется только объектный ключ `storage_ref` (`{uuid}.docx`);
  * комментарии и оценки (`TeacherComment`, `CheckReport`) — хранятся в **PostgreSQL**.
* **Доступ по ролям (JWT RS256 + Refresh Cookie / RBAC на стороне `Go Core Service`):**
  * **Студент** видит только демонстрационный топик, собственные сдачи, версии и отчёты; доступ к чужой работе, чужой черновой проверке `GET /api/v1/checks/{check_id}` (сверка `owner_user_id == jwt.user_id`) или маршрутам преподавателя/администратора по прямому URL блокируется (`403 Forbidden`), а любая загрузка или редактирование после `Topic.deadline_at` отклоняется сервером (`403 Forbidden`).
  * **Преподаватель** видит список всех студентов и их работы, статусы и отчёты в демонстрационном топике, может скачивать их `.docx` и оставлять комментарии к актуальной версии (в т. ч. до завершения ML и после истечения дедлайна).
  * **Администратор** имеет доступ **только к дашборду с общей сводной статистикой** по сданным работам в демонстрационном топике (`% сдавших`, `% соответствия ГОСТ`, средний `% ИИ`).
* **Передача во внешние сервисы:** отсутствует (включая ML-модуль — инференс локальный).

---

## 5. Отказоустойчивость (поведение при сбоях)

| Сценарий сбоя | Реакция системы и состояние данных |
| :--- | :--- |
| **Недоступен `Redis` или сетевой отказ / таймаут gRPC `Python ML Service`** | Синхронный сценарий нормоконтроля (парсинг `.docx` и проверка ГОСТ) и авторизация (JWT + `refresh_tokens` в PostgreSQL) **продолжают работать без сбоев** и отдают ГОСТ-отчёт за `< 5` сек. Файл и ГОСТ-отчёт сохраняются в `Local File Store` и PostgreSQL, ML-блок получает статус `unavailable` с понятным уведомлением пользователю, а работа переходит в статус `checked` («Не оценена»), в том числе при редактировании (`v2`). При эфемерном черновике «Только ИИ» API возвращает понятный статус `unavailable` без `500` и бесконечного polling. |
| **Внутренняя ошибка ML-инференса (`ml_status = 'failed'`)** | Воркер фиксирует `ml_status = 'failed'` в `CheckReport` (или в `ephemeral:check:{check_id}` для черновика) и условно переводит `Submission.status` из `pending` в `checked` (`WHERE status = 'pending'`), чтобы фронтенд не зависал в бесконечном polling, а пользователь видел ГОСТ-отчёт и статус ошибки ML. |
| **Некорректный формат / повреждённый `.docx` / превышение лимита размера** | Запрос отклоняется до постановки в очередь (лимит тела архива `.docx` на `Angie` и в `Go Core` — `DOCX_MAX_UPLOAD_MB=25` МБ, защита от zip-bomb в `docx` — суммарный `LimitReader` на `DOCX_MAX_XML_MB=50` МБ распакованного XML и лимит числа файлов `DOCX_MAX_ZIP_FILES=200`, валидация OOXML-структуры в `Go Core Service`), возвращается понятное сообщение об ошибке без аварийного завершения и потери существующих версий. |
| **Двойная отправка формы (повторный клик)** | Контролируется на уровне интерфейса (блокировка кнопки на время запроса) и на бэкенде (`UNIQUE(student_id, topic_id)` и `UNIQUE(submission_id, version_num)` в `service/submission.go`) без создания противоречивых статусов или скрытых дублей. |
| **Попытка загрузки или редактирования после дедлайна (`Topic.deadline_at`)** | Серверная проверка в `service/submission.go` полностью блокирует **любую** загрузку и редактирование после `deadline_at` (`403 Forbidden`, даже если работа ранее вообще не загружалась) с понятным сообщением («Срок сдачи завершён»), не изменяя состояние БД. |
| **Устаревшая задача в очереди или гонка с оценкой преподавателя** | `AI Worker Pool` проверяет актуальность `version_id` (сравнение с максимальным `version_num` для `submission_id`) и пропускает устаревшие версии; статус заявки обновляется строго условно (`WHERE id = $1 AND status = 'pending'`), не перезатирая `evaluated`. При попытке преподавателя прокомментировать устаревшую версию сервер возвращает `409 Conflict` с предложением обновить страницу. |
