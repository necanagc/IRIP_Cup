-- Справочные данные MVP: базовый эталон ГОСТ 7.32 и единственный учебный топик
-- с общим дедлайном (docs/04_architecture_and_data.md, §1 и §3).
-- Идентификаторы фиксированы, чтобы на них можно было ссылаться из кода и сидера.

-- yaml_rules заполняется сервисом при старте из configs/gost_profiles/gost_7_32_base.yaml.
INSERT INTO gost_profiles (id, code, name, department, yaml_rules)
VALUES ('00000000-0000-0000-0000-000000000732', 'gost_7_32_base', 'ГОСТ 7.32 — базовый профиль', '', '')
ON CONFLICT (code) DO NOTHING;

-- Дедлайн по умолчанию — через 30 дней после применения миграции; перед демонстрацией
-- переопределяется сидером.
INSERT INTO topics (id, title, gost_profile_id, deadline_at)
VALUES ('00000000-0000-0000-0000-000000000001', 'Учебная работа (демонстрационный топик)',
        '00000000-0000-0000-0000-000000000732', now() + interval '30 days')
ON CONFLICT (id) DO NOTHING;
