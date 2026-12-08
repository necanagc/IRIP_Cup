# Training workspace

Обучение выполняется отдельно от runtime-контейнера. Реальные студенческие
работы в этот каталог не добавляются.

## Подготовка датасета

Скачать `CoffeBank/Ru-hard-detection-dataset` из официального репозитория в
локальный каталог, например `backend-python/training/data/raw/`. Этот каталог
должен оставаться вне git.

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
python backend-python/training/train_baseline.py \
  --data-dir backend-python/training/data/processed \
  --output-dir backend-python/training/artifacts/baseline-v1
```

Baseline объединяет word TF-IDF, character TF-IDF и 10 стилометрических
признаков, затем обучает `LogisticRegression`. В output записываются
`model.joblib` и `metrics.json`. `metrics.json` является обязательным
артефактом ревью: там есть распределение классов и метрики validation/test.
