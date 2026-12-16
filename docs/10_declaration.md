# Артефакт 11. Декларация команды

 
**Ответственный (A/R):** Участник 1 (`Капитан`)

---

| Поле декларации | Сведения команды «Охранники санбоя» |
| :--- | :--- |
| **Наработки до старта** | Код до старта Чемпионата отсутствовал. До старта (02–03.12.2026) проведено предпроектное исследование актуальности среди 11 представителей ППС и руководства подразделений РТУ МИРЭА, сформулирована концепция сервиса и подготовлена документация заявки. |
| **Сторонняя основа** | **Нет** *(готовые прикладные решения, шаблоны или стартеры с бизнес-логикой не используются; продукт разрабатывается с нуля на стандартных библиотеках и открытых фреймворках)*. |
| **ИИ-инструменты** | **Gemini**, **Claude Code** — использовались при проработке архитектуры, написании фрагментов кода, тестов, текстов документации и элементов дизайна интерфейса (без передачи реальных персональных данных и внутренних данных университета). |
| **Внешние сервисы и API** | **Нет** *(в работе продукта внешние облачные сервисы, сторонние API и внешние LLM не используются; все компоненты работают локально)*. |
| **Лицензии ключевых зависимостей** | • Go (`net/http`, `archive/zip`, `encoding/xml`) — `BSD-3-Clause`<br>• `gin-gonic/gin`, `gin-contrib/cors` — `MIT`<br>• `getkin/kin-openapi` — `MIT`<br>• `oapi-codegen/runtime` — `Apache-2.0`<br>• `golang-jwt/jwt/v5` — `MIT`<br>• `google/uuid` — `BSD-3-Clause`<br>• `ilyakaznacheev/cleanenv` — `MIT`<br>• `gopkg.in/yaml.v3` — `MIT / Apache-2.0`<br>• `google.golang.org/grpc` — `Apache-2.0`<br>• `google.golang.org/protobuf` — `BSD-3-Clause`<br>• `golang.org/x/crypto` (Argon2id), `golang.org/x/text` — `BSD-3-Clause`<br>• `jackc/pgx/v5` (`pgxpool`) — `MIT`<br>• `golang-migrate` (`migrate/migrate`) — `MIT`<br>• `uber-go/zap` — `MIT`<br>• `redis/go-redis/v9` — `BSD-2-Clause`<br>• Python (CPython) — `PSF-2.0`<br>• `grpcio`, `grpcio-tools` — `Apache-2.0`<br>• `onnxruntime` — `MIT`<br>• `numpy`, `scipy`, `scikit-learn`, `joblib` — `BSD-3-Clause`<br>• `onnx`, `skl2onnx` (обучение) — `Apache-2.0`<br>• `CoffeBank/Ru-hard-detection-dataset` — `MIT`<br>• `PostgreSQL` — `PostgreSQL License`<br>• `Redis 8` (`redis:8.12.1-alpine`) — `RSALv2 / SSPLv1` *(допускает некоммерческое внутреннее использование и пилот в контуре вуза)*<br>• `Angie` (`docker.angie.software/angie`) — `BSD-2-Clause`<br>• `React`, `React DOM`, `react-router-dom`, `@tanstack/react-query`, `@base-ui/react`, `openapi-fetch`, `openapi-typescript`, `Vite`, `Tailwind CSS`, `clsx`, `tailwind-merge` — `MIT`<br>• `lucide-react` — `ISC`<br>• `TypeScript` — `Apache-2.0`<br>• Предиктивная ML-модель (`baseline-v2`, `.onnx`) — собственная разработка команды (обучена на `CoffeBank/Ru-hard-detection-dataset`) |
| **Подтверждение** | Команда подтверждает, что не использует код других команд Чемпионата и решения третьих лиц без права использования, а в открытом репозитории и демонстрационных материалах отсутствуют реальные персональные данные и секреты (ключи, пароли, токены). |
