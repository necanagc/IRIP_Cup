-- Фиксированные UUID для базового профиля ГОСТ 7.32 и единого демо-топика.
-- yaml_rules подгружается при старте Go-сервиса из configs/gost_profiles/gost_7_32_base.yaml.
INSERT INTO gost_profiles (id, code, name, department, yaml_rules)
VALUES ('00000000-0000-0000-0000-000000000732', 'gost_7_32_base', 'ГОСТ 7.32 — базовый профиль', '', '')
ON CONFLICT (code) DO NOTHING;

INSERT INTO topics (id, title, gost_profile_id, deadline_at)
VALUES ('00000000-0000-0000-0000-000000000001', 'Учебная работа (демонстрационный топик)',
        '00000000-0000-0000-0000-000000000732', now() + interval '30 days')
ON CONFLICT (id) DO NOTHING;
