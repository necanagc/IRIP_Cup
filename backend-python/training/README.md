# Training workspace

Обучение выполняется отдельно от runtime-контейнера. Реальные студенческие
работы в этот каталог не добавляются.

## Подготовка датасета

Источник: [`CoffeBank/Ru-hard-detection-dataset`](https://github.com/CoffeBank/Ru-hard-detection-dataset),
снимок `2d6477427de88ec8ad86698917fe16f49a556b81` (лицензия MIT).
Для первого эксперимента используется только `main/` (news, essay,
scientific_texts); большой дополнительный раздел `long_sc/` не загружается.
JSON-файлы находятся в `backend-python/training/data/raw/main/`. Каталог
`raw/` исключён из git: не добавляйте тексты корпуса в коммиты.

```bash
python backend-python/training/prepare_dataset.py \
  --raw-dir backend-python/training/data/raw \
  --output-dir backend-python/training/data/processed
```

Скрипт:

* принимает JSON-файлы рекурсивно;
* оставляет `human` как label `0`, `ai` и `ai+rew` как label `1`;
* удаляет записи без текста, короткие, точные и почти идентичные дубликаты
  (консервативный Jaccard-порог 0.98 по 5-словным shingles);
* объединяет оригинальный, сгенерированный и перефразированный текст по
  `genre + dataset + id`, чтобы варианты одного источника не попали в разные
  выборки;
* пишет `train.jsonl`, `validation.jsonl`, `test.jsonl` и `manifest.json`.

По умолчанию используются пропорции 80/10/10 и фиксированный seed
`20261207`. В `manifest.json` сохраняются размеры выборок, распределение
классов, жанров и статистика отброшенных записей.

Подготовка данных и обучение не смешиваются, чтобы каждую операцию можно было
воспроизвести и проверить отдельно.

## Baseline

После подготовки JSONL запускается:

```bash
PYTHONPATH=backend-python python3 -m training.train_baseline \
  --data-dir backend-python/training/data/processed \
  --output-dir backend-python/models/baseline-v2
```

Обучение выполняется на фрагментах до 2 000 символов с перекрытием 200
символов. Word TF-IDF, character TF-IDF и 10 стилометрических признаков
подаются в `LogisticRegression`; для оценки документа оценки его фрагментов
усредняются. Platt-калибровка обучается на одной части validation-групп,
пороги `review`/`high` выбираются по заданной целевой precision на другой
части; группы не пересекаются. Пороги затем фиксируются и однократно
измеряются на test.

Training-зависимости устанавливаются отдельно:

```bash
python3 -m pip install -r backend-python/training/requirements.txt
python3 -m pip install -r backend-python/requirements.txt
```

Для полного запуска создаются `model.onnx`, `preprocessor.joblib`,
`classifier.joblib`, `metrics.json` и `model_manifest.json`. ONNX экспорт
проверяется сравнением вероятностей с scikit-learn на примерах test.
Локальный каталог для экспериментов `backend-python/models/` исключён из Git,
а закоммиченные веса текущего бейзлайна (`baseline-v2`) лежат в
`backend-python/artifacts/baseline-v2/` и монтируются в compose-контейнер как
`/app/models` только для чтения.
`metrics.json` содержит confusion matrix, ROC-AUC, PR-AUC, F1, precision,
recall и Brier score на уровне документов. Для проверки метрик без ONNX
зависимостей можно добавить `--metrics-only`; такой запуск не создаёт модель
для runtime.
