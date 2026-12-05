# Артефакт 4. Архитектура и данные

> **Целевой объём по Положению:** 2 страницы (Приложение №3, критерий **Б4**)  
> **Ответственный (A/R):** Участник 3 (`Разраб. 2 (БД/API)`)  
> **Синхронизация:** `README.md`, `backend-go/internal/`, `docs/architecture.drawio`

---

## 1. Контекст и границы системы (C4 — Уровень 1)

```mermaid
flowchart LR
    Student["Студент<br/>(черновая проверка, отправка, версии до дедлайна)"] --> System["«МИРЭА Нормоконтроль»<br/>(автономный веб-сервис: Web UI, Proxy, Go Core,<br/>Python ML, PostgreSQL, Redis, Local File Store)"]
    Teacher["Преподаватель<br/>(закреплённые группы, в т.ч. из 1 студента,<br/>отчёты, комментарии)"] --> System
    Admin["Администратор кафедры<br/>(учебные группы, дедлайны,<br/>сводная аналитика)"] --> System
    System -. "Планируется на пилоте:<br/>точка входа, SSO, синхронизация групп" .-> SDO["СДО / ЛКС РТУ МИРЭА<br/>(внешняя система вуза)"]
```

* **Внутри границы продукта:** автономный веб-сервис в составе `Frontend (Web UI)`, `Angie Reverse Proxy`, `Go Core Service` (`backend-go`), `Python ML Service` (`backend-python`), `PostgreSQL`, `Redis 7.2`, файловое хранилище `Local File Store` (`data/uploads/`).
* **За границей системы (внешние системы):** СДО / ЛКС РТУ МИРЭА (в MVP сервис работает полностью автономно с локальной авторизацией и ролями; встраивание в СДО и SSO-интеграция отложены до пилота).
* **Внешние облачные сервисы и LLM API:** **не используются и не вызываются**; вся обработка текста и инференс ML-модели выполняются локально внутри контура сервиса.

---

## 2. Контейнеры и внутренняя архитектура `backend-go` (C4 — Уровень 2)

```mermaid
flowchart LR
    Front["Frontend (Web UI)<br/>Tailwind CSS · Студент / Препод / Админ"] -- "HTTPS (REST + Polling)" --> Proxy["Angie Reverse Proxy<br/>HTTPS · TLS · Routing · лимит тела 25 МБ"]
    Proxy -- "HTTP" --> GoHTTP["transport/http (Gin)<br/>Handlers · Mappers · Middleware<br/>(JWT / RBAC / OpenAPI / CORS / Logger / Recovery)"]

    subgraph GoCore["Go Core Service — Clean Architecture (backend-go/internal)"]
        App["app (Bootstrap & Wiring)<br/>старт сервиса · перезапись эталона ГОСТ (upsert)"] -. "init" .-> Service
        App -. "load YAML" .-> Gost
        GoHTTP --> Service["service (Business Logic)<br/>auth · submission · management<br/>Инварианты: проверка deadline_at до отправки;<br/>повторная отправка сбрасывает статус в «Не оценена»"]
        Service <-- "[]byte <-> ParsedDocument" --> Docx["docx (OOXML Parser)<br/>archive/zip + encoding/xml · in-memory<br/>LimitReader 50 МБ (распакованный XML, защита от zip-bomb)"]
        Service <-- "ParsedDocument <-> CheckReport" --> Gost["gost (Rule Engine & Loader)<br/>goccy/go-yaml · loader.go (GOST_PROFILES_DIR)<br/>алгоритмический нормоконтроль ГОСТ 7.32"]
        Service <--> FileRepo["repository/file_repository<br/>FileStorage (Local -> S3/MinIO-ready)"]
        Service <--> DBRepo["repository/db_repository<br/>storage/pool (pgxpool) · SQL-запросы"]
        Service <--> RedisRepo["repository/redis_repository<br/>storage/redis · enqueue AI / read TTL"]
        Worker["worker (AI Worker Pool)<br/>2–4 горутины (backpressure)<br/>пропуск устаревших version_id · WHERE status='pending'"] <-- "pop task / chunks / write TTL" --> RedisRepo
        Worker <-- "check version / save AI" --> DBRepo
        Worker <-- "chunks / scores" --> GoGRPC["transport/grpc<br/>gRPC-клиент (protoc .proto) · синхронный вызов ML"]
    end

    FileRepo <-- ".docx I/O" --> FS[("Local File Store (MVP)<br/>UPLOADS_DIR/{uuid}.docx<br/>(в БД хранится только ключ {uuid}.docx)")]
    DBRepo <-- "SQL (pgx)" --> PG[("PostgreSQL<br/>users · study_groups · group_members · submissions<br/>submission_versions · check_reports · teacher_comments · gost_profiles")]
    RedisRepo <-- "Redis protocol" --> Redis[("Redis 7.2<br/>ai_queue · ephemeral:check:{check_id}<br/>ephemeral:chunks:{check_id} (TTL 15м)")]
    GoGRPC <-- "gRPC (синхронно:<br/>CheckText(chunks) -> AIResponse)" --> PySvc["Python ML Service (stateless AI)<br/>grpcio Server · ONNX Runtime (CPU)<br/>Стилометрия (эвристики)<br/>без доступа к Redis и БД"]
```

### Соответствие слоям `backend-go/internal` и `pkg`
* `app/` (`app.go`) — сборка зависимостей, запуск HTTP-сервера и AI Worker Pool, а также стартовая инициализация профилей ГОСТ.
* `config/` (`config.go`) — конфигурация через переменные окружения / YAML (`GOST_PROFILES_DIR`, лимиты `.docx`, размер пула воркеров, таймауты).
* `domain/` (`domain.go`, `errors.go`) — доменные модели (`ParsedDocument`, `CheckReport`, `Submission`, `SubmissionVersion`, `GostProfile`, `StudyGroup`) и ошибки бизнес-логики.
* `security/` (`hash.go`, `jwt.go`) — хеширование паролей и выдача/валидация JWT-токенов (RBAC).
* `service/` (`auth.go`, `submission.go`, `management.go`) — бизнес-логика авторизации, черновых проверок, сдачи/версионирования работ, контроля дедлайнов, управления группами и расчёта аналитики.
* `docx/` (`parser.go`, `styles.go`, `extractor.go`) и `gost/` (`loader.go`, `rules.go`, `checker.go`) — независимые модули: `service` передаёт `[]byte` в `docx` и получает `ParsedDocument` (с защитой от zip-bomb через `LimitReader 50 МБ` на распакованный XML), после чего передаёт `ParsedDocument` в `gost` для проверки по ГОСТ 7.32.
* `repository/` (`db_repository.go`, `file_repository.go`, `redis_repository.go`) и `repository/storage/` (`pool.go`, `redis.go`) — доступ к PostgreSQL (`pgxpool`), локальному файловому хранилищу `data/uploads/` (в БД хранится только `storage_ref`) и очереди/кэшу Redis.
* `worker/` (`worker.go`) и `transport/grpc/` (`ml_client.go`) — пул горутин, забирающий задачи из `ai_queue` и синхронно вызывающий stateless `Python ML Service` по gRPC (`contracts/proto/ml.proto`, кодогенерация через `protoc`). `Python ML Service` работает исключительно как stateless AI-сервис и **не взаимодействует с Redis или PostgreSQL**.
* `transport/http/` (`router.go`, `handlers.go`, `mapper.go`, `middleware/`) и `gen/` (`openapi`, `proto`) — HTTP-транспорт Gin, middleware (`cors`, `jwt`, `rbac`, `openapi`, `logger`, `recovery`) и сгенерированные контракты.
* `pkg/logger/` (`logger.go`) — структурированное логирование (`uber-go/zap`).

### Загрузка профилей ГОСТ (`GostProfile` bootstrap)
В MVP пользовательское создание/редактирование пресетов через UI отключено, но на уровне `backend-go` заложен расширяемый механизм загрузки профилей:
* `backend-go/internal/gost/loader.go` читает и валидирует `.yaml`-файлы из директории `GOST_PROFILES_DIR` (`./configs/gost_profiles`, в Docker Compose смонтирован volume);
* при каждом старте приложения (`backend-go/internal/app/app.go` → `backend-go/internal/service/management.go`) выполняется SQL upsert (`INSERT ... ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, department = EXCLUDED.department, yaml_rules = EXCLUDED.yaml_rules, updated_at = NOW()`), чтобы изменения в `gost_7_32_base.yaml` автоматически перезаписывали эталон в таблице `gost_profiles` PostgreSQL;
* при создании учебной группы (`StudyGroup`) бэкенд автоматически подставляет `id` базового профиля (`code = 'gost_7_32_base'`), а для черновых самопроверок этот эталон используется напрямую.

### Эфемерные черновые проверки, защита от IDOR и Polling (Redis TTL)
Для черновой самопроверки с включённой оценкой ИИ («Только ИИ» или «ГОСТ + ИИ») без сохранения файла на диск и без записи в PostgreSQL используется простая и безопасная двухключевая схема в Redis:
1. **Изоляция доступа (защита от IDOR):** `Go Core Service` генерирует UUID `check_id` и записывает в ключ `ephemeral:check:{check_id}` (TTL **15 минут**) JSON-состояние, обязательно включающее `owner_user_id` (из JWT-клейма `sub`), `gost_status` (`passed | warnings | failed | skipped`), `gost_errors` (если ГОСТ включён), `ml_status` (`queued`) и пустой `ml_result`. При каждом запросе `GET /api/checks/{check_id}` сервис сверяет `owner_user_id == jwt.user_id` — попытка открыть чужой `check_id` по прямой ссылке отклоняется с `403 Forbidden` (без единого запроса к БД).
2. **Передача текста без записи `.docx` на диск:** Go извлекает чанки текста из `.docx` в памяти (`docx/extractor.go`, с ограничением объёма извлечённого текста до 2 МБ) и сохраняет их во временный ключ `ephemeral:chunks:{check_id}` (TTL **15 минут**), а в очередь `ai_queue` кладёт лёгкое сообщение `{type: "ephemeral", check_id}`.
3. **Обработка и очистка:** воркер `AI Worker Pool` забирает задачу, считывает `ephemeral:chunks:{check_id}`, синхронно вызывает `Python ML Service`, дописывает `ml_status = done`, `ai_probability_score` и `flagged_chunks` в `ephemeral:check:{check_id}` (сохраняя оставшийся TTL) и сразу удаляет (`DEL`) `ephemeral:chunks:{check_id}`, не засоряя память Redis.
4. **Polling и истечение TTL:** фронтенд опрашивает `GET /api/checks/{check_id}` до завершения ML. По истечении 15 минут ключ автоматически удаляется Redis, и API возвращает `404 Not Found` / `410 Gone` с предложением повторить черновую проверку.

---

## 3. Логическая модель данных (основные сущности)

```mermaid
erDiagram
    User ||--o{ StudyGroup : "курирует (teacher_id)"
    User ||--o{ GroupMember : "состоит в группах (student_id)"
    StudyGroup ||--o{ GroupMember : "включает студентов (group_id)"
    User ||--o{ Submission : "сдаёт (student_id)"
    User ||--o{ TeacherComment : "оставляет (teacher_id)"
    GostProfile ||--o{ StudyGroup : "привязан (gost_profile_id)"
    StudyGroup ||--o{ Submission : "содержит (group_id)"
    Submission ||--o{ SubmissionVersion : "имеет версии"
    Submission ||--o{ TeacherComment : "имеет комментарии"
    SubmissionVersion ||--o{ TeacherComment : "комментируется (version_id)"
    SubmissionVersion ||--|| CheckReport : "имеет отчёт"

    User {
        uuid id PK
        string login UK
        string password_hash
        enum role "student | teacher | admin"
        string display_name
        timestamp created_at
    }
    StudyGroup {
        uuid id PK
        string title
        string work_type "свободная строка (КР, практика, ВКР и др.)"
        int course
        string direction
        string stream
        uuid gost_profile_id FK
        uuid teacher_id FK
        timestamp deadline_at
    }
    GroupMember {
        uuid group_id PK,FK
        uuid student_id PK,FK
        timestamp joined_at
    }
    GostProfile {
        uuid id PK
        string code UK
        string name
        string department
        text yaml_rules
        timestamp updated_at
    }
    Submission {
        uuid id PK
        uuid student_id FK "UNIQUE(student_id, group_id)"
        uuid group_id FK "UNIQUE(student_id, group_id)"
        enum status "pending | checked | evaluated"
        timestamp created_at
        timestamp updated_at
    }
    SubmissionVersion {
        uuid id PK
        uuid submission_id FK "UNIQUE(submission_id, version_num)"
        int version_num "UNIQUE(submission_id, version_num)"
        string file_name
        enum file_format "docx"
        string storage_ref "{uuid}.docx (объектный ключ, путь в UPLOADS_DIR)"
        timestamp created_at
    }
    CheckReport {
        uuid id PK
        uuid version_id UK,FK
        enum gost_status "passed | warnings | failed"
        jsonb gost_errors_json "[{chapter, quote, rule_code, severity, message}]"
        enum ml_status "skipped | queued | done | failed | unavailable"
        float ai_probability_score "nullable (NULL при skipped/queued/failed/unavailable)"
        jsonb flagged_chunks_json "[{chapter, quote, ai_probability}]"
        timestamp created_at
        timestamp updated_at
    }
    TeacherComment {
        uuid id PK
        uuid submission_id FK "FK(submission_id, version_id) -> SubmissionVersion"
        uuid version_id FK "FK(submission_id, version_id) -> SubmissionVersion"
        uuid teacher_id FK
        text comment_text
        timestamp created_at
    }
```

### Ключевые ограничения целостности, жизненный цикл статусов и аналитика
* **Отсутствие циклической ссылки `Submission <-> SubmissionVersion`:** поле `current_version_id` у `Submission` убрано. Актуальная версия работы всегда однозначно определяется максимальным `version_num` в таблице `SubmissionVersion` (ограничение `UNIQUE(submission_id, version_num)` и индекс `(submission_id, version_num DESC)`).
* **Защита от дублей заявок:** ограничение `UNIQUE(student_id, group_id)` в `Submission` гарантирует, что у студента в рамках одной группы есть одна карточка сдачи; при редактировании работа перезаписывается новой версией (`v1` → `v2`, ...) с сохранением истории версий.
* **Связь студент ↔ группа (`GroupMember`) и индивидуальное ведение:** преподаватель всегда работает со студентами через закреплённые за ним учебные группы (`StudyGroup.teacher_id` + `GroupMember`). Для исключительных случаев индивидуального закрепления администратор создаёт отдельную учебную группу из **одного студента** — отдельная таблица связей `преподаватель ↔ студент` не требуется. Поле `StudyGroup.work_type` хранится свободной строкой, так как видов работ в учебном процессе может быть много.
* **Целостность комментариев и право оценки после дедлайна:** в `TeacherComment` действует составной внешний ключ `(submission_id, version_id) REFERENCES submission_versions(submission_id, id)`, исключающий расхождение между заявкой и версией. Преподаватель **может** оставлять комментарии и переводить уже сданные работы в «Оценена» и **после** истечения `StudyGroup.deadline_at` — дедлайн ограничивает только загрузку/редактирование работы студентом.
* **Объектные ключи файлов (`storage_ref`):** в `SubmissionVersion.storage_ref` хранится только объектный ключ `{uuid}.docx` без жёсткого префикса пути (`./data/uploads/` задаётся через `UPLOADS_DIR`), что обеспечивает перенос на S3/MinIO без миграции БД.
* **Nullability и JSON-структура `CheckReport`:** `ai_probability_score` допускает `NULL` (пока `ml_status` равен `queued`, `skipped`, `failed` или `unavailable`, чтобы `0.0` не путался с отсутствием оценки); поле `updated_at` фиксирует момент дозаписи ML-результата воркером. Поле `gost_errors_json` хранит массив нарушений `{chapter, quote, rule_code, severity, message}`, а `flagged_chunks_json` — массив фрагментов `{chapter, quote, ai_probability}`.
* **Маппинг статусов БД → UI, защита от гонки и инвариант дедлайна:**
  * *Нет записи в `Submission`* (студент есть в `GroupMember`) → в UI **«Не сдана»**.
  * `pending` → в UI **«Не оценена»** *(в обработке ML)*: файл и ГОСТ-отчёт сохранены, ожидается результат из `ai_queue`.
  * `checked` → в UI **«Не оценена»** *(проверена)*: ГОСТ-отчёт и ML-оценка завершены (либо ML получил статус `unavailable`), работа ожидает проверки преподавателя.
  * `evaluated` → в UI **«Оценена»**: преподаватель оставил комментарий к работе.
  * **Защита от race condition (воркер ML vs преподаватель):** при завершении ML-инференса воркер переводит `Submission.status` из `pending` в `checked` строго условным обновлением `UPDATE submissions SET status = 'checked', updated_at = NOW() WHERE id = $1 AND status = 'pending'`. Если преподаватель успел оставить комментарий раньше завершения ML, статус `evaluated` не перезатирается.
  * **Проверка дедлайна (включая первую отправку) и повторная отправка:** серверная проверка `StudyGroup.deadline_at` выполняется **как при первой отправке работы, так и при редактировании** — после дедлайна загрузка блокируется (`403 Forbidden`). До истечения `deadline_at` студент может загрузить новую версию через **«Редактировать»** (в том числе после статуса `evaluated`), и статус работы автоматически сбрасывается обратно в **«Не оценена»** (`pending` → `checked`).
* **Формулы сводной аналитики Администратора:**
  * Расчёт выполняется строго по **сданным работам** (`Submission`), беря для каждого студента в группе только его **актуальную (последнюю после редактирования) версию** (`MAX(version_num)`):
    * **% сдавших** = `(число студентов с записью Submission / число студентов в GroupMember) × 100%`;
    * **% соответствия ГОСТ** = `(число сданных работ с gost_status = 'passed' / общее число сданных работ в выборке) × 100%`;
    * **% результатов проверки на ИИ** = среднее арифметическое `ai_probability_score` (в %) по сданным работам с завершённой ML-оценкой (`ml_status = 'done'`).
  * Разрезы агрегации: по учебным группам (`StudyGroup.id`), по потоку / курсу / направлению (`stream`, `course`, `direction`), по преподавателям (`teacher_id`).

---

## 4. Персональные данные (ПДн) и разграничение доступа

* **Статус в прототипе и на демонстрации Чемпионата:** реальные персональные данные (ФИО студентов и преподавателей, реальные учебные группы и работы) **не обрабатываются и не хранятся**. В системе используются исключительно синтетические тестовые учётные записи и обезличенные тестовые `.docx`-документы.
* **Какие данные в боевом пилоте относятся к ПДн и где хранятся:**
  * учётные данные пользователей (`User.login`, `User.display_name`, `User.role`) — хранятся в **PostgreSQL** (`users`);
  * файлы студенческих работ (`.docx`) — хранятся в файловом хранилище (`UPLOADS_DIR/{uuid}.docx`, на пилоте — S3/MinIO внутри контура вуза), а в PostgreSQL сохраняется только объектный ключ `storage_ref` (`{uuid}.docx`);
  * комментарии и оценки (`TeacherComment`, `CheckReport`) — хранятся в **PostgreSQL**.
* **Доступ по ролям (JWT / RBAC на стороне `Go Core Service`):**
  * **Студент** видит только свои группы (через `GroupMember`), собственные сдачи и отчёты; доступ к чужой работе или чужой черновой проверке `GET /api/checks/{check_id}` (сверка `owner_user_id == jwt.user_id`) по прямому URL блокируется (`403 Forbidden`), а отправка работы или новой версии после `deadline_at` отклоняется сервером.
  * **Преподаватель** видит работы, статусы и отчёты **только студентов, находящихся в закреплённых за ним группах** (`StudyGroup.teacher_id`, включая индивидуальные группы из 1 студента для исключительных случаев), может скачивать их `.docx` и оставлять комментарии (в т. ч. после истечения дедлайна).
  * **Администратор** управляет учебными группами (название, тип работы, курс, направление, поток, дедлайн, назначение преподавателя и студентов, включая группы из 1 студента) и просматривает сводную аналитику: процент сдавших, процент соответствия ГОСТ и средний процент ИИ по сданным работам в разрезах по группам, по потоку/курсу/направлению в целом и по преподавателям.
* **Передача во внешние сервисы:** отсутствует (включая ML-модуль — инференс локальный).

---

## 5. Отказоустойчивость (поведение при сбоях)

| Сценарий сбоя | Реакция системы и состояние данных |
| :--- | :--- |
| **Недоступен `Redis` или `Python ML Service`** | Синхронный сценарий нормоконтроля (парсинг `.docx` и проверка ГОСТ) **продолжает работать без сбоев** и отдаёт ГОСТ-отчёт за `< 5` сек. Файл и ГОСТ-отчёт сохраняются в файловом хранилище и PostgreSQL, ML-блок получает статус `unavailable` с понятным уведомлением пользователю, а работа переходит в статус `checked` («Не оценена»). |
| **Некорректный формат / повреждённый `.docx` / превышение лимита размера** | Запрос отклоняется до постановки в очередь (лимит тела архива `.docx` на `Angie` — 25 МБ, защита от zip-bomb при распаковке XML в `docx` — `LimitReader 50 МБ`, валидация OOXML-структуры в `Go Core Service`), возвращается понятное сообщение об ошибке без аварийного завершения и потери существующих версий. |
| **Двойная отправка формы (повторный клик)** | Контролируется на уровне интерфейса (блокировка кнопки на время запроса) и на бэкенде (`UNIQUE(student_id, group_id)` и `UNIQUE(submission_id, version_num)` в `service/submission.go`) без создания противоречивых статусов или скрытых дублей. |
| **Попытка отправки или редактирования после дедлайна (`deadline_at`)** | Серверная проверка в `service/submission.go` отклоняет как первую отправку, так и загрузку новой версии после `deadline_at` (`403 Forbidden`) с понятным сообщением («Срок сдачи завершён»), не изменяя существующую версию и статус работы. |
| **Устаревшая задача в очереди или гонка с оценкой преподавателя** | `AI Worker Pool` проверяет актуальность `version_id` (сравнение с максимальным `version_num` для `submission_id`) и пропускает устаревшие версии. Статус заявки обновляется строго условно (`WHERE id = $1 AND status = 'pending'`), поэтому завершение ML не перезатирает статус `evaluated`, если преподаватель уже успел оценить работу. |
