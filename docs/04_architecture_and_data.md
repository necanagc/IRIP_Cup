# Артефакт 4. Архитектура и данные

> **Целевой объём по Положению:** 2 страницы (Приложение №3, критерий **Б4**)  
> **Ответственный (A/R):** Участник 3 (`Разраб. 2 (БД/API)`)  
> **Синхронизация:** `README.md`, `backend-go/internal/`, `docs/architecture.drawio`

---

## 1. Контекст и границы системы (C4 — Уровень 1)

```mermaid
flowchart LR
    Student["Студент<br/>(черновая проверка, загрузка и перезапись работы<br/>в единый демо-топик до дедлайна)"] --> System["«МИРЭА Нормоконтроль»<br/>(автономный веб-сервис: Web UI, Proxy, Go Core,<br/>Python ML, PostgreSQL, Redis 8, Local File Store)"]
    Teacher["Преподаватель<br/>(список студентов демо-топика, просмотр отчётов,<br/>скачивание .docx, комментарии)"] --> System
    Admin["Администратор<br/>(дашборд со сводной статистикой:<br/>общая и в разрезе групп студента)"] --> System
    System -. "Планируется на пилоте:<br/>точка входа, SSO, управление группами,<br/>синхронизация топиков" .-> SDO["СДО / ЛКС РТУ МИРЭА<br/>(внешняя система вуза)"]
```

* **Внутри границы продукта:** автономный веб-сервис в составе `Frontend (React + TypeScript + Vite + Tailwind CSS)`, `Angie Reverse Proxy`, `Go Core Service` (`backend-go`), `Python ML Service` (`backend-python`), `PostgreSQL`, `Redis 8` (лицензия `RSALv2`), файловое хранилище `Local File Store` (`STORAGE_LOCAL_DIR`, Docker volume `uploads_data`).
* **Упрощение области сдачи в MVP:** в прототипе действует **один преднастроенный демонстрационный топик** (`Topic`) с общим дедлайном (`deadline_at`) и базовым эталоном ГОСТ 7.32 (`gost_7_32_base.yaml`). Отдельной сущности и управления учебными группами нет — у студента (`User` с `role = 'student'`) хранится только поле `group_name` **исключительно для расчёта статистики по группам** на дашборде администратора. Истории версий файлов нет: при редактировании новая загрузка перезаписывает предыдущую с фиксацией даты и времени загрузки (`uploaded_at`) в БД.
* **За границей системы (внешние системы):** СДО / ЛКС РТУ МИРЭА (в MVP сервис работает полностью автономно с локальной авторизацией на JWT + refresh-токенах и ролями; встраивание в СДО, SSO, управление группами и синхронизация топиков отложены до пилота).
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
        GoHTTP --> Service["service (Business Logic)<br/>auth (access + refresh) · submission · management<br/>Инварианты: проверка Topic.deadline_at до любой отправки/правки;<br/>перезапись файла + uploaded_at; повторная отправка → «Не оценена»; 409 при перезаписи"]
        Service <-- "[]byte <-> ParsedDocument" --> Docx["docx (OOXML Parser & Extractor)<br/>archive/zip + encoding/xml · in-memory<br/>LimitReader (DOCX_MAX_XML_MB=50 МБ) + лимит файлов (DOCX_MAX_ZIP_FILES=200)"]
        Service <-- "ParsedDocument <-> CheckReport" --> Gost["gost (Rule Engine & Loader)<br/>goccy/go-yaml · loader.go (GOST_PROFILES_DIR)<br/>алгоритмический нормоконтроль ГОСТ 7.32"]
        Service <--> FileRepo["repository/file_repository<br/>FileStorage (Local -> S3/MinIO-ready)"]
        Service <--> DBRepo["repository/db_repository<br/>storage/pool (pgxpool) · SQL-запросы"]
        Service <--> RedisRepo["repository/redis_repository<br/>storage/redis · enqueue AI / read TTL"]
        Worker["worker (AI Worker Pool)<br/>2–4 горутины (ML_WORKER_CONCURRENCY)<br/>пропуск устаревших загрузок<br/>WHERE status='pending' (done/failed/unavailable)"] <-- "pop task / ephemeral chunks / write TTL" --> RedisRepo
        Worker <-- "check uploaded_at / get storage_ref / save AI" --> DBRepo
        Worker -- "read .docx (submission)" --> FileRepo
        Worker -- "extract chunks" --> Docx
        Worker <-- "chunks / scores" --> GoGRPC["transport/grpc<br/>gRPC-клиент (protoc .proto) · синхронный вызов ML"]
    end

    FileRepo <-- ".docx I/O" --> FS[("Local File Store (MVP)<br/>STORAGE_LOCAL_DIR/{uuid}.docx<br/>(volume uploads_data · в БД ключ {uuid}.docx · S3/MinIO-ready)")]
    DBRepo <-- "SQL (pgx)" --> PG[("PostgreSQL<br/>users (+group_name) · refresh_tokens · topics · submissions<br/>check_reports · teacher_comments · gost_profiles")]
    RedisRepo <-- "Redis protocol" --> Redis[("Redis 8 (RSALv2)<br/>ai_queue · ephemeral:check:{check_id}<br/>ephemeral:chunks:{check_id} (TTL 15м)")]
    GoGRPC <-- "gRPC (синхронно:<br/>CheckText(chunks) -> AIResponse)" --> PySvc["Python ML Service (stateless AI)<br/>grpcio Server · ONNX Runtime (CPU)<br/>Стилометрия (эвристики)<br/>без доступа к Redis и БД"]
```

### Соответствие слоям `backend-go/internal` и `pkg`
* `app/` (`app.go`) — сборка зависимостей, запуск HTTP-сервера и AI Worker Pool, а также стартовая инициализация эталона ГОСТ.
* `config/` (`config.go`) — конфигурация через переменные окружения (`HTTP_SERVER_*`, `CORS_*`, `COOKIE_*`, `POSTGRES_*`, `REDIS_*`, `ARGON_*`, `JWT_*`, `DOCX_MAX_UPLOAD_MB`, `DOCX_MAX_XML_MB`, `DOCX_MAX_ZIP_FILES`, `GOST_PROFILES_DIR`, `STORAGE_LOCAL_DIR`, `ML_SERVICE_GRPC_ADDR`, `ML_GRPC_TIMEOUT`, `ML_WORKER_CONCURRENCY`, `LOGGER_*`).
* `domain/` (`domain.go`, `errors.go`) — доменные модели (`User` с полем `group_name` для студентов, `RefreshToken`, `ParsedDocument`, `CheckReport`, `Topic`, `Submission`, `TeacherComment`, `GostProfile`) и ошибки бизнес-логики.
* `security/` (`hash.go`, `jwt.go`) — `Argon2id`-хеширование паролей (`ARGON_*`), хеширование refresh-токенов и выдача/валидация асимметричных JWT (`RS256`, ключи `JWT_PRIVATE_KEY_PATH` / `JWT_PUBLIC_KEY_PATH`): короткоживущий access-токен (`JWT_ACCESS_TOKEN_TTL=15m`) и refresh-токен (`JWT_REFRESH_TOKEN_TTL=720h`) в `HttpOnly` cookie (`COOKIE_NAME=refresh_token`, `COOKIE_PATH=/api/v1/auth`) с хранением и отзывом сессий в PostgreSQL (`refresh_tokens`), чтобы авторизация и обновление токенов оставались полностью работоспособными даже при сбое Redis.
* `service/` (`auth.go`, `submission.go`, `management.go`) — бизнес-логика авторизации (login / refresh / logout), черновых проверок, загрузки и перезаписи работ в единый демо-топик (с обновлением `uploaded_at`), контроля дедлайна, комментирования преподавателем и расчёта сводной статистики для дашборда администратора — общей и по группам студентов (`User.group_name`) (а также SQL upsert эталона ГОСТ при старте).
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

1. **Официальная сдача (`{type: "submission", submission_id, uploaded_at}`):**
   * `service/submission.go` сохраняет `.docx` через `file_repository` (`STORAGE_LOCAL_DIR/{uuid}.docx`), создаёт или обновляет `Submission` (при редактировании новая загрузка перезаписывает старую: удаляется прежний файл из `Local File Store`, обновляются `file_name`, `storage_ref`, дата и время загрузки `uploaded_at`, инкрементируется `upload_count`), перезаписывает `CheckReport` (`ml_status = 'queued'`) в PostgreSQL и отправляет в `ai_queue` только лёгкий идентификатор (`submission_id`, `uploaded_at`) — текст документа в Redis не дублируется.
   * Если Redis недоступен уже на этапе постановки задачи, сервис не прерывает сдачу: сохраняет файл и ГОСТ-отчёт с `ml_status = 'unavailable'` и сразу устанавливает `Submission.status = 'checked'`, отображая ошибку/недоступность ИИ-оценки **без последующей автоматической перепроверки**.
   * Воркер `AI Worker Pool` забирает задачу, проверяет в `db_repository`, что `uploaded_at` задачи совпадает с актуальным `Submission.uploaded_at` (задачи от уже перезаписанных загрузок пропускаются), получает `storage_ref`, считывает `.docx` через `file_repository` и извлекает текстовые чанки через `docx/extractor.go` (с ограничением объёма извлечённого текста до 2 МБ).
   * После синхронного gRPC-вызова `Python ML Service` воркер записывает результат в `CheckReport`:
     * `ml_status = 'done'` — успешный расчёт;
     * `ml_status = 'unavailable'` — сетевая недоступность или таймаут gRPC (`ML_GRPC_TIMEOUT`) до `Python ML Service` (пользователю показывается ошибка недоступности ИИ, без последующей автоматической перепроверки);
     * `ml_status = 'failed'` — внутренняя ошибка обработки/инференса на стороне ML-сервиса (фиксируется ошибка без последующей автоматической перепроверки).
   * При любом терминальном исходе (`done | failed | unavailable`) воркер переводит `Submission.status` в `checked` строго условно (`WHERE id = $1 AND status = 'pending'`). Такой подход предотвращает зависание polling и не перезатирает уже выставленный статус `evaluated`; при сбое Redis/ML система честно выдаёт ошибку по блоку ИИ без фоновой дообработки (при желании студент может повторить загрузку/проверку до дедлайна).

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
    Submission ||--|| CheckReport : "имеет отчёт (перезаписывается)"
    Submission ||--o{ TeacherComment : "имеет комментарии"

    User {
        uuid id PK
        string login UK
        string password_hash "Argon2id"
        enum role "student | teacher | admin"
        string display_name
        string group_name "nullable (только для role='student', для статистики по группам)"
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
        string file_name
        enum file_format "docx"
        string storage_ref "{uuid}.docx (объектный ключ в STORAGE_LOCAL_DIR)"
        enum status "pending | checked | evaluated"
        int upload_count "счётчик загрузок/перезаписей (default 1)"
        timestamp uploaded_at "дата и время последней загрузки (NOT NULL)"
        timestamp created_at
        timestamp updated_at
    }
    CheckReport {
        uuid id PK
        uuid submission_id UK,FK "1:1 с Submission (перезаписывается при редактировании)"
        enum gost_status "passed | warnings | failed"
        jsonb gost_errors_json "[{chapter, quote, rule_code, severity: error|warning, message}]"
        enum ml_status "queued | done | failed | unavailable"
        float ai_probability_score "0.0..1.0, nullable (NULL при queued/failed/unavailable)"
        jsonb flagged_chunks_json "[{chapter, quote, ai_probability (0.0..1.0)}]"
        timestamp created_at
        timestamp updated_at
    }
    TeacherComment {
        uuid id PK
        uuid submission_id FK
        uuid teacher_id FK
        text comment_text
        timestamp submission_uploaded_at "снимок Submission.uploaded_at на момент комментария"
        timestamp created_at
    }
```

### Ключевые ограничения целостности, типы контрактов, жизненный цикл статусов и статистика
* **Единый демонстрационный топик (`Topic`) и учебная группа у студента (`User.group_name`):**
  * В MVP отдельных таблиц и управления учебными группами (`StudyGroup` / `GroupMember`) нет. У сущности студента (`User` с `role = 'student'`) есть строковое поле `group_name` (для `teacher` и `admin` — `NULL`), которое используется **исключительно для расчёта статистики по группам** на дашборде Администратора.
  * В таблице `Topic` преднастроена **одна запись** (демонстрационный топик) с обязательным сроком сдачи `deadline_at NOT NULL` и ссылкой на базовый эталон `gost_7_32_base`. Изменение `Topic.deadline_at` через UI в MVP не предусмотрено (задаётся в seed/конфигурации).
* **Сессии с refresh-токенами (`RefreshToken`):**
  * При входе выдаётся короткоживущий access JWT (`RS256`, `15m`) и refresh-токен (`720h`) в `HttpOnly` cookie (`/api/v1/auth`). В таблице `refresh_tokens` хранится только криптографический хеш токена (`token_hash`) и срок действия (`expires_at`); при обновлении выполняется ротация (предыдущий токен помечается `revoked_at`), при выходе — отзыв сессии.
* **Перезапись работы без истории версий (`Submission` + `uploaded_at`):**
  * Ограничение `UNIQUE(student_id, topic_id)` в `Submission` гарантирует ровно одну запись сдачи у студента в демонстрационном топике. Истории версий файлов в MVP нет: при редактировании до дедлайна новый `.docx` **перезаписывает предыдущий** (прежний файл удаляется из `Local File Store`, в `Submission` обновляются `file_name`, `storage_ref`, фиксируется новая дата и время загрузки `uploaded_at`, инкрементируется счётчик `upload_count`, а связанный `CheckReport` перезаписывается новым отчётом).
  * **Защита от оценки устаревшей загрузки (`409 Conflict`):** при добавлении комментария `service/submission.go` сверяет переданный клиентом снимок `uploaded_at` с актуальным `Submission.uploaded_at`. Если студент успел перезаписать работу, пока у преподавателя была открыта вкладка со старым файлом, сервер возвращает **`409 Conflict`** («Студент обновил работу, обновите страницу»), не переводя новую загрузку в `evaluated`. В `TeacherComment` сохраняется `submission_uploaded_at` — к какой именно загрузке был оставлен комментарий.
  * Преподаватель **может** оставить комментарий к актуальной работе:
    * даже если ML-оценка ещё находится в очереди (`status = 'pending'`, `ml_status = 'queued'`) — статус работы сразу переходит в `evaluated`, а воркер после завершения ML дозапишет скор в `CheckReport`, не сбрасывая `evaluated`;
    * **после** истечения `Topic.deadline_at` — дедлайн ограничивает только загрузку и редактирование работы студентом;
    * повторно к уже оценённой работе — создаётся новая запись в `TeacherComment`, статус остаётся `evaluated`.
* **Объектные ключи файлов (`storage_ref`):** в `Submission.storage_ref` хранится только объектный ключ `{uuid}.docx` без жёсткого префикса пути (`STORAGE_LOCAL_DIR` задаётся через переменную окружения), что обеспечивает перенос на S3/MinIO без миграции БД.
* **Схемы полей и домены значений `CheckReport` (база для будущих OpenAPI и `.proto` контрактов):**
  * Конкретный перечень HTTP-эндпоинтов и RPC-методов будет формализован командой в `contracts/openapi/openapi.yaml` и `contracts/proto/ml.proto`, но базовые типы и перечисления данных фиксируются заранее для простоты описания контрактов:
  * `gost_status`: `passed` (массив ошибок пуст), `warnings` (нет `"error"`, есть ≥ 1 `"warning"`), `failed` (есть ≥ 1 `"error"`).
  * `gost_errors_json`: массив объектов `{chapter: string, quote: string, rule_code: string, severity: "error" | "warning", message: string}`.
  * `ml_status`: в таблице `CheckReport` допустимы значения `queued | done | failed | unavailable` *(значение `skipped` используется только в эфемерных черновых проверках Redis при режиме «Только ГОСТ»)*.
  * `ai_probability_score`: `float` в диапазоне **`0.0..1.0`**, допускает `NULL` (пока `ml_status` равен `queued`, `failed` или `unavailable`, чтобы `0.0` не путался с отсутствием оценки; в UI и на дашборде отображается в процентах `0–100%`). Поле `flagged_chunks_json` хранит массив `{chapter: string, quote: string, ai_probability: float (0.0..1.0)}`, а `updated_at` фиксирует момент записи ML-результата.
* **Маппинг статусов БД → UI, защита от гонок и жёсткий инвариант дедлайна:**
  * *Нет записи в `Submission`* (у пользователя с `role = 'student'`) → в UI **«Не сдана»**.
  * `pending` → в UI **«Не оценена»** *(в обработке ML)*: файл и ГОСТ-отчёт сохранены, ожидается результат из `ai_queue`.
  * `checked` → в UI **«Не оценена»** *(проверена)*: ГОСТ-отчёт готов, а ML-оценка завершена любым терминальным исходом (`ml_status IN ('done', 'failed', 'unavailable')`); работа ожидает проверки преподавателя.
  * `evaluated` → в UI **«Оценена»**: преподаватель оставил комментарий к актуальной работе.
  * **Защита от race condition (воркер ML vs преподаватель / перезапись) и зависания в `pending`:** воркер сверяет `uploaded_at` задачи с `Submission.uploaded_at` (пропуская устаревшие задачи от перезаписанных файлов) и при любом терминальном исходе ML (`done`, `failed`, `unavailable`) переводит `Submission.status` из `pending` в `checked` строго условно (`WHERE id = $1 AND status = 'pending'`). При `failed` / `unavailable` система просто фиксирует и отображает ошибку без последующей автоматической перепроверки.
  * **Жёсткий запрет загрузки и редактирования после дедлайна:** серверная проверка `Topic.deadline_at` выполняется **при любой операции загрузки и редактирования**. После истечения `Topic.deadline_at` работа **никак не может быть загружена или отредактирована** (`403 Forbidden`), **даже если ранее студент вообще не загружал работу**.
  * **Повторная отправка до дедлайна (включая сценарий недоступного Redis):** до истечения `Topic.deadline_at` студент может перезаписать работу через **«Редактировать»** (в том числе после статуса `evaluated`) — обновляются файл, `uploaded_at` и отчёты, а статус работы автоматически сбрасывается обратно в **«Не оценена»** (`pending`, если задача поставлена в Redis, либо сразу `checked` с `ml_status = 'unavailable'`, если Redis недоступен в момент редактирования).
* **Формулы дашборда сводной статистики Администратора (общей и в разрезе групп `User.group_name`, с защитой от деления на ноль):**
  * Расчёт выполняется по демонстрационному топику по **сданным работам** (`Submission`) — **в целом по топику и отдельно по каждой учебной группе (`User.group_name`)**:
    * **% сдавших** = `(число студентов с записью Submission / общее число студентов role = 'student' в выборке) × 100%`; при `0` студентов API возвращает `null` (в UI — «Нет данных»).
    * **% соответствия ГОСТ** = `(число сданных работ с gost_status = 'passed' / общее число сданных работ в выборке) × 100%` *(работы со статусами `warnings` и `failed` не засчитываются как строго соответствующие ГОСТ)*; при `0` сданных работ возвращается `null` («Нет данных»).
    * **средний % ИИ** = `AVG(ai_probability_score) × 100%` по сданным работам с завершённой ML-оценкой (`ml_status = 'done'`); при `0` таких работ возвращается `null` («Нет данных»).
  * Учебная группа (`User.group_name`) используется в MVP исключительно для этого разреза статистики; управление группами и аналитика по потокам/преподавателям вынесены на этап пилота.

---

## 4. Персональные данные (ПДн) и разграничение доступа

* **Статус в прототипе и на демонстрации Чемпионата:** реальные персональные данные (ФИО студентов и преподавателей, реальные учебные группы и работы) **не обрабатываются и не хранятся**. В системе используются исключительно синтетические тестовые учётные записи, вымышленные обозначения групп и обезличенные тестовые `.docx`-документы.
* **Какие данные в боевом пилоте относятся к ПДн и где хранятся:**
  * учётные данные пользователей (`User.login`, `User.display_name`, `User.role`, `User.group_name`) и хеши refresh-сессий (`RefreshToken`) — хранятся в **PostgreSQL** (`users`, `refresh_tokens`);
  * файлы студенческих работ (`.docx`) — хранятся в файловом хранилище (`STORAGE_LOCAL_DIR/{uuid}.docx`, Docker volume `uploads_data`, на пилоте — S3/MinIO внутри контура вуза), а в PostgreSQL в `Submission.storage_ref` сохраняется только объектный ключ `{uuid}.docx` и дата загрузки `uploaded_at`;
  * комментарии и оценки (`TeacherComment`, `CheckReport`) — хранятся в **PostgreSQL**.
* **Доступ по ролям (JWT RS256 + Refresh Cookie / RBAC на стороне `Go Core Service`):**
  * **Студент** видит только демонстрационный топик, собственную сдачу и отчёты; доступ к чужой работе, чужой черновой проверке `GET /api/v1/checks/{check_id}` (сверка `owner_user_id == jwt.user_id`) или маршрутам преподавателя/администратора по прямому URL блокируется (`403 Forbidden`), а любая загрузка или редактирование после `Topic.deadline_at` отклоняется сервером (`403 Forbidden`).
  * **Преподаватель** видит список всех студентов и их работы, статусы, даты загрузки и отчёты в демонстрационном топике, может скачивать их `.docx` и оставлять комментарии к актуальной работе (в т. ч. до завершения ML и после истечения дедлайна).
  * **Администратор** имеет доступ **только к дашборду со сводной статистикой** по сданным работам в демонстрационном топике — общей и в разрезе групп студента `User.group_name` (`% сдавших`, `% соответствия ГОСТ`, средний `% ИИ`).
* **Передача во внешние сервисы:** отсутствует (включая ML-модуль — инференс локальный).

---

## 5. Отказоустойчивость (поведение при сбоях)

| Сценарий сбоя | Реакция системы и состояние данных |
| :--- | :--- |
| **Недоступен `Redis` или сетевой отказ / таймаут gRPC `Python ML Service`** | Синхронный сценарий нормоконтроля (парсинг `.docx` и проверка ГОСТ) и авторизация (JWT + `refresh_tokens` в PostgreSQL) **продолжают работать без сбоев** и отдают ГОСТ-отчёт за `< 5` сек. Файл и ГОСТ-отчёт сохраняются в `Local File Store` и PostgreSQL, ML-блок получает статус `unavailable` с понятным сообщением об ошибке (**без последующей автоматической перепроверки**), а работа переходит в статус `checked` («Не оценена»). При эфемерном черновике «Только ИИ» API возвращает понятный статус `unavailable` без `500` и бесконечного polling. |
| **Внутренняя ошибка ML-инференса (`ml_status = 'failed'`)** | Воркер фиксирует `ml_status = 'failed'` в `CheckReport` (или в `ephemeral:check:{check_id}` для черновика) и условно переводит `Submission.status` из `pending` в `checked` (`WHERE status = 'pending'`), отображая ошибку ИИ-проверки **без последующей автоматической перепроверки** и без зависания polling. |
| **Некорректный формат / повреждённый `.docx` / превышение лимита размера** | Запрос отклоняется до постановки в очередь (лимит тела архива `.docx` на `Angie` и в `Go Core` — `DOCX_MAX_UPLOAD_MB=25` МБ, защита от zip-bomb в `docx` — суммарный `LimitReader` на `DOCX_MAX_XML_MB=50` МБ распакованного XML и лимит числа файлов `DOCX_MAX_ZIP_FILES=200`, валидация OOXML-структуры в `Go Core Service`), возвращается понятное сообщение об ошибке без аварийного завершения и без перезаписи существующей работы. |
| **Двойная отправка формы (повторный клик)** | Контролируется на уровне интерфейса (блокировка кнопки на время запроса) и на бэкенде (`UNIQUE(student_id, topic_id)` в `service/submission.go`) без создания противоречивых статусов или скрытых дублей. |
| **Попытка загрузки или редактирования после дедлайна (`Topic.deadline_at`)** | Серверная проверка в `service/submission.go` полностью блокирует **любую** загрузку и редактирование после `deadline_at` (`403 Forbidden`, даже если работа ранее вообще не загружалась) с понятным сообщением («Срок сдачи завершён»), не изменяя состояние БД. |
| **Устаревшая задача в очереди или гонка с оценкой преподавателя** | `AI Worker Pool` проверяет актуальность задачи по `Submission.uploaded_at` и пропускает задачи от уже перезаписанных файлов; статус заявки обновляется строго условно (`WHERE id = $1 AND status = 'pending'`), не перезатирая `evaluated`. При попытке преподавателя прокомментировать работу, которую студент уже успел перезаписать, сервер возвращает `409 Conflict` с предложением обновить страницу. |
