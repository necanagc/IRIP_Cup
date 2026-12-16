# МИРЭА Нормоконтроль

> **Команда:** «Охранники санбоя»  
> **Направление:** Учебный процесс

**«МИРЭА Нормоконтроль»** — веб-сервис для автоматической проверки `.docx`-работ по ГОСТ 7.32, локальной оценки текста на признаки ИИ-генерации и отслеживания сдачи курсовых и ВКР.

Подробные продуктовые артефакты, архитектура и сценарии лежат в папке [`docs/`](docs/00_overview_and_raci.md) — здесь собраны только общий обзор, инструкция запуска и порядок проверки.

---

## Что умеет сервис и роли

* **Студент:** может сколько угодно раз прогнать черновик (только ГОСТ, только ИИ или оба модуля) и отправить итоговую работу в общий учебный топик до дедлайна (новая отправка перезаписывает старый файл и сбрасывает статус в «Не оценена»).
* **Преподаватель:** видит список студентов и их статусы, открывает отчёты ГОСТ и ИИ-индикатора, может скачать `.docx`, оставить комментарий и перевести работу в статус «Оценена».
* **Администратор:** смотрит дашборд со сводной статистикой по сданным работам, общей и в разрезе учебных групп (`% сдавших`, `% соответствия ГОСТ`, средний `% ИИ`).

### Основные компоненты
* `Frontend` (`React + TypeScript + Vite + Tailwind CSS`) — веб-интерфейс с адаптацией под мобильные экраны.
* `Angie` — обратный прокси (TLS, маршрутизация, `client_max_body_size 26m` под лимит `.docx` 25 МБ).
* `Go Core Service` (`backend-go`) — авторизация (JWT `RS256` + refresh-токены в PostgreSQL, ограничение попыток входа), разбор `.docx` в памяти, движок правил ГОСТ 7.32, очередь и пул воркеров для ML.
* `Python ML Service` (`backend-python`) — stateless gRPC-сервис с локальной ONNX-моделью (`baseline-v2`) и стилометрическими эвристиками.
* `PostgreSQL`, `Redis 8`, `Local File Store` — база данных, очередь и временный кэш для черновых ИИ-проверок (`TTL 15 мин`) и локальный том для `.docx`.

---

## Внешние сервисы и безопасность

* **Внешние облака и API:** не используются. Все файлы, тексты и ML-модель обрабатываются внутри контура сервиса без отправки наружу.
* **Персональные данные и секреты:** в репозитории нет реальных ФИО, учебных работ, паролей, ключей и токенов. Вся демонстрация работает на синтетических учётных записях и обезличенных `.docx`.

---

## Запуск и настройка

### 1. Зависимости
* `Docker` и `Docker Compose`
* `make`, `openssl`
* `Go` (для выполнения `make seed` с хоста; при локальном запуске без контейнеров также понадобятся Python 3.11+, в контейнере — 3.13, Node.js, PostgreSQL и Redis 8)

### 2. Настройка переменных окружения
Шаблон конфигурации без реальных секретов находится в корневом файле [`.env.example`](.env.example).

**Деплой и сеть (Compose / прокси):**
* `DOMAIN` — доменное имя стенда в production-конфигурации (`deployments/docker-compose.prod.yml`).
* `ACME_EMAIL` — адрес электронной почты для автоматического выпуска TLS-сертификата Let's Encrypt в Angie (production).
* `HTTP_PORT` — внешний HTTP-порт прокси Angie (по умолчанию в `docker-compose.yml` — `80`).
* `HTTPS_PORT` — внешний HTTPS-порт прокси Angie (по умолчанию в `docker-compose.yml` — `443`).
* `VITE_API_URL` — базовый URL API для сборки фронтенда (по умолчанию `/api/v1`).

**HTTP-сервер, CORS и Cookie (`backend-go`):**
* `HTTP_SERVER_PORT` — порт HTTP-сервера Go-бэкенда (по умолчанию `8080`).
* `HTTP_SERVER_READ_TIMEOUT` — максимальное время чтения HTTP-запроса (`30s`).
* `HTTP_SERVER_READ_HEADER_TIMEOUT` — таймаут чтения заголовков запроса (`5s`).
* `HTTP_SERVER_WRITE_TIMEOUT` — таймаут записи HTTP-ответа (`60s`).
* `HTTP_SERVER_IDLE_TIMEOUT` — время жизни idle keep-alive соединений (`120s`).
* `HTTP_SERVER_SHUT_DOWN_TIMEOUT` — таймаут корректного завершения сервера (`5s`).
* `CORS_ALLOWED_ORIGINS` — список разрешённых origin через запятую (`http://localhost,http://localhost:5173`; в prod переопределяется на `https://${DOMAIN}`).
* `COOKIE_NAME` — имя cookie для refresh-токена (`refresh_token`).
* `COOKIE_PATH` — путь действия refresh cookie (`/api/v1/auth`).
* `COOKIE_DOMAIN` — домен cookie (пусто для привязки к текущему хосту).
* `COOKIE_SECURE` — флаг передачи cookie только по HTTPS (`false` локально, `true` в prod).
* `COOKIE_HTTP_ONLY` — запрет чтения cookie из JavaScript (`true`).
* `COOKIE_SAME_SITE` — политика `SameSite` для refresh cookie (`lax`).

**PostgreSQL:**
* `POSTGRES_USER` — пользователь БД (в шаблоне локально `postgres`).
* `POSTGRES_PASSWORD` — пароль пользователя БД (для prod задаётся отдельным секретом, в шаблоне локальная заглушка `postgres`).
* `POSTGRES_HOST` — хост БД (в Docker-сети `db`).
* `POSTGRES_PORT` — порт PostgreSQL (`5432`).
* `POSTGRES_DB` — имя базы данных (`gostcontrol`).
* `POSTGRES_SSL_MODE` — режим TLS для подключения к PostgreSQL (`disable` внутри локальной Docker-сети).
* `POSTGRES_MAX_CONNS` — максимум соединений в пуле `pgxpool` (`25`).
* `POSTGRES_MIN_CONNS` — минимум поддерживаемых соединений в пуле (`5`).
* `POSTGRES_MAX_CONN_LIFETIME` — максимальное время жизни соединения (`1h`).
* `POSTGRES_MAX_CONN_IDLE_TIME` — максимальное время простоя соединения (`30m`).
* `POSTGRES_HEALTH_CHECK_PERIOD` — интервал проверки соединений пула (`1m`).
* `POSTGRES_CONNECT_TIMEOUT` — таймаут установки соединения с БД (`5s`).
* `POSTGRES_STATEMENT_TIMEOUT` — таймаут выполнения SQL-запроса (`30s`).

**Redis 8:**
* `REDIS_HOST` — хост Redis (в Docker-сети `redis`).
* `REDIS_PORT` — порт Redis (`6379`).
* `REDIS_DB` — номер базы Redis (`0`).
* `REDIS_USER` — имя пользователя Redis ACL (`default`).
* `REDIS_PASSWORD` — пароль Redis (пусто локально; обязателен в prod).
* `REDIS_POOL_SIZE` — размер пула соединений Redis (`20`).
* `REDIS_MIN_IDLE_CONNS` — минимум idle-соединений в пуле (`5`).
* `REDIS_POOL_TIMEOUT` — таймаут ожидания соединения из пула (`1s`).
* `REDIS_CONN_MAX_IDLE_TIME` — время жизни idle-соединения (`5m`).
* `REDIS_DIAL_TIMEOUT` — таймаут подключения к Redis (`2s`).
* `REDIS_READ_TIMEOUT` — таймаут чтения из Redis (`800ms`).
* `REDIS_WRITE_TIMEOUT` — таймаут записи в Redis (`800ms`).
* `REDIS_MAX_RETRIES` — число повторов команд Redis (`3`).
* `REDIS_AI_QUEUE_KEY` — имя ключа списка-очереди задач ML (`ai_queue`).
* `REDIS_EPHEMERAL_CHECK_TTL` — время хранения временных ИИ-черновиков в Redis (`15m`).

**Безопасность (`Argon2id` и `JWT`):**
* `ARGON_MEMORY` — объём памяти для хеширования паролей `Argon2id` в КиБ (`65536`).
* `ARGON_ITERATIONS` — число проходов `Argon2id` (`3`).
* `ARGON_PARALLELISM` — число потоков `Argon2id` (`1`).
* `ARGON_SALT_LENGTH` — длина соли в байтах (`16`).
* `ARGON_KEY_LENGTH` — длина генерируемого хеша в байтах (`32`).
* `JWT_PRIVATE_KEY_PATH` — путь к приватному RSA-ключу подписи access-токенов (`./certs/private.pem`, в контейнере `/app/certs/private.pem`).
* `JWT_PUBLIC_KEY_PATH` — путь к публичному RSA-ключу проверки JWT (`./certs/public.pem`, в контейнере `/app/certs/public.pem`).
* `JWT_REFRESH_TOKEN_TTL` — срок жизни refresh-токена (`720h` / 30 дней).
* `JWT_ACCESS_TOKEN_TTL` — срок жизни access JWT (`15m`).

**Проверка `.docx`, ГОСТ, хранилище и логи:**
* `DOCX_MAX_UPLOAD_MB` — максимальный размер загружаемого `.docx`-файла в МБ (`25`).
* `DOCX_MAX_XML_MB` — лимит суммарного объёма распакованного XML в `.docx` против zip-бомб в МБ (`50`).
* `DOCX_MAX_ZIP_FILES` — максимальное число файлов внутри архива `.docx` (`1000`).
* `GOST_PROFILES_DIR` — каталог YAML-профилей ГОСТ (`./configs/gost_profiles`, в контейнере `/app/configs/gost_profiles`).
* `STORAGE_LOCAL_DIR` — локальный каталог сохранения сданных `.docx` (`./data/uploads`, в контейнере `/app/data/uploads`).
* `LOGGER_LEVEL` — уровень логирования (`debug` локально, `info` в prod; в `docker-compose.yml` также передаётся в `backend-python` как `LOG_LEVEL`).
* `LOGGER_STATUS` — режим логгера (`development` или `production`; в `docker-compose.yml` также передаётся в `backend-python` как `APP_ENV`).

**ML-сервис и фоновые воркеры (`backend-go`):**
* `ML_SERVICE_GRPC_ADDR` — адрес `Python ML Service` для Go-воркеров (`ml:50051`).
* `ML_GRPC_TIMEOUT` — таймаут синхронного gRPC-вызова анализа (`30s`).
* `ML_WORKER_CONCURRENCY` — количество параллельных Go-воркеров разбора `ai_queue` (`2`).

**Внутренние переменные `Python ML Service` (`backend-python/app/config.py`, заданы по умолчанию и в `docker-compose.yml`; добавлять в `.env.example` не требуется):**
* `GRPC_HOST` / `GRPC_PORT` — хост и порт gRPC-сервера (`0.0.0.0:50051`).
* `ML_MODEL_PATH` / `ML_MODEL_MANIFEST_PATH` — пути к ONNX-модели и манифесту внутри контейнера (`/app/models/baseline-v2/model.onnx` и `/app/models/baseline-v2/model_manifest.json`, монтируется из `backend-python/artifacts`).
* `ML_MAX_TEXT_BYTES` / `ML_MAX_FRAGMENTS` / `ML_MIN_FRAGMENT_CHARS` — лимиты предобработки текста (`2097152` байт / 2 МБ, `256` фрагментов, минимум `80` символов на фрагмент).
* `ML_MODEL_VERSION` — резервный идентификатор версии при недоступности манифеста (`baseline-unavailable`).

### 3. Команды запуска и подготовка тестовых данных

**Основной способ (развёрнутый стенд):** веб-сервис развёрнут по адресу [https://mirea-normcontrol.me](https://mirea-normcontrol.me); тестовые учётные записи передаются организаторам и судьям закрытым способом, а архив сборки и SHA-256 прикладываются к пакету сдачи.

**Запасной способ (локально через Docker Compose):**
```bash
# 1. Скопировать шаблон конфигурации в корень проекта
cp .env.example .env

# 2. Сгенерировать локальные RSA-ключи для JWT (в папку ./certs/)
make gen-certs

# 3. Собрать и поднять сервисы (PostgreSQL, автомиграции с базовым профилем ГОСТ и демо-топиком, Redis 8, Go Core, Python ML, Frontend, Angie)
docker compose up --build -d

# 4. Загрузить синтетических пользователей в БД (3 студента, преподаватель, администратор)
make seed
```

### 4. Тестовые учётные записи и сценарий проверки
* По одной синтетической учётной записи для каждой роли (**Студент**, **Преподаватель**, **Администратор**) передаются организаторам закрытым каналом.
* Тестовые `.docx`-файлы подготавливаются отдельно без реальных персональных данных и загружаются через интерфейс (при локальной проверке с нуля сдаваемых работ ещё нет).
* Короткий маршрут проверки:
  1. Зайти под **Студентом**, на вкладке **«Самопроверка»** выбрать режим **«Только ГОСТ 7.32»** и загрузить тестовый `.docx` с ошибками («Выбрать .docx и проверить») — отчёт должен открыться быстрее 5 секунд.
  2. Перейти на вкладку **«Сдача работы»** и отправить файл («Отправить преподавателю») — ГОСТ-отчёт виден сразу, а скор ИИ догружается асинхронно.
  3. Обновить страницу и перезайти под **Студентом** — работа и время загрузки сохранены; заменить файл через **«Заменить файл (.docx)»**.
  4. Зайти под **Преподавателем** — открыть работу, посмотреть оба отчёта и оставить комментарий (статус станет «Оценена»).
  5. Проверить граничный ввод (пустой файл 0 байт или пустая форма входа/комментария, файл не `.docx`, блокировка кнопки при загрузке) и доступ с телефона.

Подробные сценарии (для квалификации и экспресс-демо на защите) описаны в [docs/08_prototype_and_demo_card.md](docs/08_prototype_and_demo_card.md).

---

## Документация (`docs/`)

| Файл | Содержание |
| :--- | :--- |
| [docs/00_overview_and_raci.md](docs/00_overview_and_raci.md) | Навигация по документам и RACI-матрица команды |
| [docs/01_product_passport.md](docs/01_product_passport.md) | Паспорт продукта и итоги обсуждений с ППС |
| [docs/02_analogs_and_uniqueness.md](docs/02_analogs_and_uniqueness.md) | Анализ аналогов и отличия решения |
| [docs/03_scope.md](docs/03_scope.md) | Границы продукта: MVP, пилот и что не делаем |
| [docs/04_architecture_and_data.md](docs/04_architecture_and_data.md) | Архитектура (C4 L1–L2), модель данных, ПДн и отказоустойчивость |
| [docs/05_mvp_stories.md](docs/05_mvp_stories.md) | Пользовательские истории MVP и User Flow |
| [docs/06_value_and_metrics.md](docs/06_value_and_metrics.md) | Ценность для университета и продуктовые метрики |
| [docs/07_implementation_realism.md](docs/07_implementation_realism.md) | План внедрения и пилота |
| [docs/08_prototype_and_demo_card.md](docs/08_prototype_and_demo_card.md) | Карточка сценария, экспресс-демо на защите и маршруты проверки |
| [docs/09_presentation_and_vision.md](docs/09_presentation_and_vision.md) | Видение продукта, презентация 7+1 и карточки инцидентов |
| [docs/10_declaration.md](docs/10_declaration.md) | Декларация команды (наработки, ИИ, внешние API, лицензии) |
| [docs/11_submission_checklist.md](docs/11_submission_checklist.md) | Чек-лист перед сдачей и защитой |
| [docs/12_ml_architecture.md](docs/12_ml_architecture.md) | Архитектура и спецификация локального ML-индикатора |
| [C4 L1](docs/images/C4_L1_Context.png) / [Architecture (C4 L2)](docs/images/Architecture.png) / [ER](docs/images/ERDiagram.png) / [User Flow](docs/images/UserFlow.png) | Диаграммы архитектуры (C4 L1–L2), модели данных (ER) и пользовательских сценариев (исходники `.drawio` в `docs/images/src/`) |

---

## Команда

**«Охранники санбоя»** (5 участников; ФИО и контакты переданы организаторам в закрытой заявке):
* **Участник 1 (Капитан)** — продуктовая аналитика, документация, координация, участие в разработке на Go и фронтенде, UI/UX-дизайн, тестирование, презентация и защита.
* **Участник 2** — парсер `.docx` и движок ГОСТ 7.32 на Go, UI/UX-дизайн, фронтенд, оформление презентации.
* **Участник 3** — бэкенд на Go (HTTP API, JWT/RBAC), PostgreSQL, статистика, участие во фронтенде.
* **Участник 4** — бэкенд на Go (модуль ГОСТ, Redis-очередь, воркеры, gRPC-клиент), контракты `.proto`/OpenAPI, инфраструктура (Docker, Angie), участие во фронтенде.
* **Участник 5** — ML-модель (ONNX + стилометрия) и Python gRPC-сервис.

---

## Подтверждение капитана

Я, Счётчиков Олег Евгеньевич, капитан команды «Охранники санбоя», подтверждаю, что прототип по ссылке [https://mirea-normcontrol.me](https://mirea-normcontrol.me) собран из коммита `3a6b29f6872614e3fc1fb73c153ed9335fdd5c25` и соответствует переданным материалам и сборке `IRIP_Cup-3a6b29f.zip`, `SHA-256: 0bca8232c6667621baad989db3e196694540feddda9d0d5aa1420461e0e4e4e7`.
