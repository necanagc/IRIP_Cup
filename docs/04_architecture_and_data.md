# Артефакт 4. Архитектура и данные

> **Целевой объём по Положению:** 2 страницы (Приложение №3, критерий **Б4**)  
> **Ответственный (A/R):** Участник 3 (`Разраб. 2 (БД/API)`)  
> **Синхронизация:** `README.md`, `backend-go/internal/`, `docs/architecture.drawio`

---

## 1. Контекст и границы системы (C4 — Уровень 1)

```mermaid
flowchart LR
    Student["Студент<br/>(черновая проверка, отправка, версии)"] --> System["«МИРЭА Нормоконтроль»<br/>(Web UI, Proxy, Go Core, Python ML,<br/>PostgreSQL, Redis, Local File Store)"]
    Teacher["Преподаватель<br/>(проверка групп, отчёты, комментарии)"] --> System
    Admin["Администратор кафедры<br/>(группы, YAML-профили ГОСТ, статистика)"] --> System
    System -. "Планируется на пилоте:<br/>точка входа, роли, группы" .-> SDO["СДО / ЛКС РТУ МИРЭА<br/>(внешняя система вуза)"]
```

* **Внутри границы продукта:** `Frontend (Web UI)`, `Angie Reverse Proxy`, `Go Core Service` (`backend-go`), `Python ML Service` (`backend-python`), `PostgreSQL`, `Redis 7.2`, файловое хранилище `Local File Store` (`data/uploads/`).
* **За границей системы (внешние системы):** СДО / ЛКС РТУ МИРЭА (в MVP точка входа с контекстом типа работы эмулируется; прямая интеграция отложена до пилота).
* **Внешние облачные сервисы и LLM API:** **не используются и не вызываются**; вся обработка текста и инференс ML-модели выполняются локально внутри контура сервиса.

---

## 2. Контейнеры и внутренняя архитектура `backend-go` (C4 — Уровень 2)

```mermaid
flowchart LR
    Front["Frontend (Web UI)<br/>Tailwind CSS · Студент / Препод / Админ"] -- "HTTPS (REST + Polling)" --> Proxy["Angie Reverse Proxy<br/>HTTPS · TLS · Routing · лимит тела 25 МБ"]
    Proxy -- "HTTP" --> GoHTTP["Go Core Service: transport/http (Gin)<br/>Handlers · DTO & Mappers · Auth (JWT/RBAC) · Polling API"]

    subgraph GoCore["Go Core Service — Clean Architecture (backend-go/internal)"]
        GoHTTP --> Service["service (Business Logic)<br/>auth · submission · management<br/>Инварианты (запрет правок после «Оценена»)"]
        Service --> Docx["docx (OOXML Parser)<br/>archive/zip + encoding/xml · in-memory"]
        Docx --> Gost["gost (Rule Engine)<br/>goccy/go-yaml · алгоритмический нормоконтроль"]
        Service --> FileRepo["repository/file_repository<br/>FileStorage (Local -> S3-ready)"]
        Service --> DBRepo["repository/db_repository<br/>pgxpool · SQL-запросы"]
        Service --> RedisRepo["repository/redis_repository<br/>enqueue AI / read TTL"]
        Worker["worker (AI Worker Pool)<br/>2–4 горутины (backpressure)<br/>пропуск устаревших version_id"] <-- "pop task / write TTL" --> RedisRepo
        Worker -- "save AI (сдача)" --> DBRepo
        Worker <-- "chunks / scores" --> GoGRPC["transport/grpc<br/>gRPC-клиент (.proto) · синхронный вызов ML"]
    end

    FileRepo -- ".docx I/O" --> FS[("Local File Store (MVP)<br/>data/uploads/{uuid}.docx<br/>(ссылка хранится в PostgreSQL)")]
    DBRepo -- "SQL (pgx)" --> PG[("PostgreSQL<br/>users · groups · submissions · versions<br/>reports · comments · gost_profiles")]
    RedisRepo <-- "Redis protocol" --> Redis[("Redis 7.2<br/>ai_queue · ephemeral:check (TTL 15м)")]
    GoGRPC <-- "gRPC (синхронно:<br/>CheckText(chunks) -> AIResponse)" --> PySvc["Python ML Service (stateless)<br/>grpcio Server · ONNX Runtime (CPU)<br/>Стилометрия (эвристики)"]
```

### Соответствие слоям `backend-go/internal`
* `domain/` (`domain.go`, `errors.go`) — доменные модели (`ParsedDocument`, `CheckReport`, `SubmissionVersion`, `GostProfile`) и ошибки бизнес-логики.
* `config/` (`config.go`) — конфигурация через переменные окружения / YAML (лимиты `.docx`, размер пула воркеров, таймауты).
* `security/` (`hash.go`, `jwt.go`) — хеширование паролей и выдача/валидация JWT-токенов (RBAC).
* `service/` (`auth.go`, `submission.go`, `management.go`) — сценарии авторизации, проверки/сдачи работ, управления группами и пресетами.
* `docx/` (`parser.go`, `styles.go`, `extractor.go`) и `gost/` (`loader.go`, `rules.go`, `checker.go`) — потоковый разбор OOXML в памяти и проверка по YAML-профилям (`configs/gost_profiles/`).
* `repository/` (`db_repository.go`, `file_repository.go`, `redis_repository.go`, `storage/`) — доступ к PostgreSQL (`pgxpool`), файлам в `data/uploads/` (с хранением только `storage_ref` в БД) и очереди/кэшу в Redis.
* `worker/` (`worker.go`) и `transport/grpc/` (`ml_client.go`) — пул горутин, забирающий задачи из `ai_queue` и синхронно вызывающий stateless `Python ML Service` по gRPC.

---

## 3. Логическая модель данных (основные сущности)

```mermaid
erDiagram
    User ||--o{ StudyGroup : "курирует (teacher_id)"
    User ||--o{ Submission : "сдаёт (student_id)"
    User ||--o{ TeacherComment : "оставляет (teacher_id)"
    GostProfile ||--o{ StudyGroup : "привязан (gost_profile_id)"
    StudyGroup ||--o{ Submission : "содержит (group_id)"
    Submission ||--o{ SubmissionVersion : "имеет версии"
    Submission ||--o{ TeacherComment : "имеет комментарии"
    SubmissionVersion ||--|| CheckReport : "имеет отчёт"

    User {
        uuid id
        string login
        string password_hash
        enum role "student | teacher | admin"
        string display_name
    }
    StudyGroup {
        uuid id
        string title
        string work_type
        uuid gost_profile_id
        uuid teacher_id
    }
    GostProfile {
        uuid id
        string name
        string department
        text yaml_rules
        timestamp updated_at
    }
    Submission {
        uuid id
        uuid student_id
        uuid group_id
        enum status "pending | checked | evaluated"
        uuid current_version_id
    }
    SubmissionVersion {
        uuid id
        uuid submission_id
        int version_num
        string file_name
        enum file_format "docx"
        string storage_ref "data/uploads/{uuid}.docx"
        timestamp created_at
    }
    CheckReport {
        uuid id
        uuid version_id
        string gost_status
        jsonb gost_errors_json
        enum ml_status "skipped | queued | done | failed | unavailable"
        float ai_probability_score
        jsonb flagged_chunks_json
    }
    TeacherComment {
        uuid id
        uuid submission_id
        uuid teacher_id
        text comment_text
        timestamp created_at
    }
```

---

## 4. Персональные данные (ПДн) и разграничение доступа

* **Статус в прототипе и на демонстрации Чемпионата:** реальные персональные данные (ФИО студентов и преподавателей, реальные учебные группы и работы) **не обрабатываются и не хранятся**. В системе используются исключительно синтетические тестовые учётные записи и обезличенные тестовые `.docx`-документы.
* **Какие данные в боевом пилоте относятся к ПДн и где хранятся:**
  * учётные данные пользователей (`User.login`, `User.display_name`, `User.role`) — хранятся в **PostgreSQL** (`users`);
  * файлы студенческих работ (`.docx`) — хранятся в файловом хранилище (`data/uploads/{uuid}.docx`, на пилоте — S3/MinIO внутри контура вуза), а в PostgreSQL сохраняется только ссылка `storage_ref`;
  * комментарии и оценки (`TeacherComment`, `CheckReport`) — хранятся в **PostgreSQL**.
* **Доступ по ролям (JWT / RBAC на стороне `Go Core Service`):**
  * **Студент** видит только собственные сдачи и отчёты; доступ к чужой работе по прямому URL блокируется.
  * **Преподаватель** видит работы и отчёты только закреплённых за ним учебных групп, может оставлять комментарии и управлять пресетами.
  * **Администратор** управляет учебными группами, профилями ГОСТ и просматривает агрегированную статистику.
* **Передача во внешние сервисы:** отсутствует (включая ML-модуль — инференс локальный).

---

## 5. Отказоустойчивость (поведение при сбоях)

| Сценарий сбоя | Реакция системы и состояние данных |
| :--- | :--- |
| **Недоступен `Redis` или `Python ML Service`** | Синхронный сценарий нормоконтроля (парсинг `.docx` и проверка ГОСТ) **продолжает работать без сбоев** и отдаёт ГОСТ-отчёт за `< 5` сек. Файл и ГОСТ-отчёт сохраняются в `data/uploads/` и PostgreSQL, ML-блок получает статус `unavailable` с понятным уведомлением пользователю. |
| **Некорректный формат / повреждённый `.docx` / превышение лимита размера** | Запрос отклоняется до постановки в очередь (лимит тела на `Angie` — 25 МБ, проверка расширения/OOXML-структуры в `Go Core Service`), возвращается понятное сообщение об ошибке без аварийного завершения и потери существующих версий. |
| **Двойная отправка формы (повторный клик)** | Контролируется на уровне интерфейса и состояния версии в `service/submission.go` без создания противоречивых статусов или скрытых дублей. |
| **Устаревшая задача в очереди после загрузки новой версии («Редактировать»)** | `AI Worker Pool` проверяет актуальность `version_id` и пропускает устаревшие версии, чтобы старый ML-скор не перезаписал новую версию работы. |
