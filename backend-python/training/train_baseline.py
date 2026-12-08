#!/usr/bin/env python3
"""Train and evaluate the first interpretable AI-text detection baseline."""

from __future__ import annotations

import argparse
import json
import math
import re
from collections import Counter
from pathlib import Path
from typing import Any

import joblib
import numpy as np
from scipy.sparse import csr_matrix, hstack
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import (
    accuracy_score,
    average_precision_score,
    brier_score_loss,
    f1_score,
    precision_score,
    recall_score,
    roc_auc_score,
)


STYLE_FEATURE_NAMES = (
    "chars_per_word",
    "words_per_sentence",
    "sentence_length_std",
    "type_token_ratio",
    "punctuation_per_word",
    "digit_ratio",
    "uppercase_ratio",
    "paragraph_length_mean",
    "paragraph_length_std",
    "short_sentence_ratio",
)
SENTENCE_RE = re.compile(r"[^.!?\n]+")
WORD_RE = re.compile(r"[\w]+", re.UNICODE)
PUNCT_RE = re.compile(r"[^\w\s]", re.UNICODE)


def load_split(path: Path) -> tuple[list[str], np.ndarray, list[dict[str, Any]]]:
    texts: list[str] = []
    labels: list[int] = []
    rows: list[dict[str, Any]] = []
    with path.open(encoding="utf-8") as handle:
        for line_number, line in enumerate(handle, 1):
            if not line.strip():
                continue
            try:
                row = json.loads(line)
            except json.JSONDecodeError as exc:
                raise ValueError(f"invalid JSON in {path}:{line_number}: {exc}") from exc
            if not isinstance(row.get("text"), str) or row.get("label") not in (0, 1):
                raise ValueError(f"invalid text/label in {path}:{line_number}")
            texts.append(row["text"])
            labels.append(int(row["label"]))
            rows.append(row)
    if not texts:
        raise ValueError(f"empty split: {path}")
    return texts, np.asarray(labels, dtype=np.int64), rows


def stylometry(texts: list[str]) -> csr_matrix:
    features: list[list[float]] = []
    for text in texts:
        words = WORD_RE.findall(text.casefold())
        sentences = [s.strip() for s in SENTENCE_RE.findall(text) if s.strip()]
        sentence_lengths = [len(WORD_RE.findall(sentence)) for sentence in sentences]
        paragraphs = [p.strip() for p in text.splitlines() if p.strip()]
        word_count = max(len(words), 1)
        sentence_count = max(len(sentence_lengths), 1)
        mean_sentence = sum(sentence_lengths) / sentence_count
        variance = sum((length - mean_sentence) ** 2 for length in sentence_lengths) / sentence_count
        unique_words = len(set(words)) / word_count
        features.append(
            [
                len(text) / word_count,
                mean_sentence,
                math.sqrt(variance),
                unique_words,
                len(PUNCT_RE.findall(text)) / word_count,
                sum(char.isdigit() for char in text) / max(len(text), 1),
                sum(char.isupper() for char in text) / max(len(text), 1),
                sum(len(WORD_RE.findall(p)) for p in paragraphs) / max(len(paragraphs), 1),
                float(np.std([len(WORD_RE.findall(p)) for p in paragraphs])) if paragraphs else 0.0,
                sum(length <= 7 for length in sentence_lengths) / sentence_count,
            ]
        )
    return csr_matrix(np.asarray(features, dtype=np.float32))


def make_features(
    train_texts: list[str],
    other_texts: list[str],
    *,
    word_vectorizer: TfidfVectorizer,
    char_vectorizer: TfidfVectorizer,
) -> tuple[csr_matrix, csr_matrix]:
    train_word = word_vectorizer.fit_transform(train_texts)
    train_char = char_vectorizer.fit_transform(train_texts)
    other_word = word_vectorizer.transform(other_texts)
    other_char = char_vectorizer.transform(other_texts)
    return (
        hstack([train_word, train_char, stylometry(train_texts)], format="csr"),
        hstack([other_word, other_char, stylometry(other_texts)], format="csr"),
    )


def metrics(y_true: np.ndarray, probabilities: np.ndarray, threshold: float = 0.5) -> dict[str, float | None]:
    predictions = (probabilities >= threshold).astype(np.int64)
    result: dict[str, float | None] = {
        "threshold": threshold,
        "accuracy": float(accuracy_score(y_true, predictions)),
        "precision": float(precision_score(y_true, predictions, zero_division=0)),
        "recall": float(recall_score(y_true, predictions, zero_division=0)),
        "f1": float(f1_score(y_true, predictions, zero_division=0)),
        "brier": float(brier_score_loss(y_true, probabilities)),
        "roc_auc": None,
        "average_precision": None,
    }
    if len(np.unique(y_true)) == 2:
        result["roc_auc"] = float(roc_auc_score(y_true, probabilities))
        result["average_precision"] = float(average_precision_score(y_true, probabilities))
    return result


def class_counts(labels: np.ndarray) -> dict[str, int]:
    return {str(label): int(count) for label, count in sorted(Counter(labels.tolist()).items())}


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--data-dir", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=20261207)
    parser.add_argument("--max-features", type=int, default=100_000)
    return parser


def main() -> int:
    args = build_parser().parse_args()
    train_texts, y_train, _ = load_split(args.data_dir / "train.jsonl")
    validation_texts, y_validation, _ = load_split(args.data_dir / "validation.jsonl")
    test_texts, y_test, _ = load_split(args.data_dir / "test.jsonl")
    for split_name, labels in (
        ("train", y_train),
        ("validation", y_validation),
        ("test", y_test),
    ):
        if len(np.unique(labels)) < 2:
            raise SystemExit(f"{split_name} split must contain both labels")

    word_vectorizer = TfidfVectorizer(
        analyzer="word",
        ngram_range=(1, 2),
        min_df=1,
        max_features=args.max_features,
        sublinear_tf=True,
    )
    char_vectorizer = TfidfVectorizer(
        analyzer="char",
        ngram_range=(3, 5),
        min_df=1,
        max_features=args.max_features,
        sublinear_tf=True,
    )
    train_matrix, validation_matrix = make_features(
        train_texts,
        validation_texts,
        word_vectorizer=word_vectorizer,
        char_vectorizer=char_vectorizer,
    )
    test_matrix = hstack(
        [
            word_vectorizer.transform(test_texts),
            char_vectorizer.transform(test_texts),
            stylometry(test_texts),
        ],
        format="csr",
    )

    classifier = LogisticRegression(
        max_iter=1_000,
        class_weight="balanced",
        random_state=args.seed,
        solver="liblinear",
    )
    classifier.fit(train_matrix, y_train)
    validation_probabilities = classifier.predict_proba(validation_matrix)[:, 1]
    test_probabilities = classifier.predict_proba(test_matrix)[:, 1]

    report = {
        "model_type": "tfidf_word_char_plus_stylometry_logistic_regression",
        "seed": args.seed,
        "style_features": list(STYLE_FEATURE_NAMES),
        "splits": {
            "train": {"records": len(y_train), "labels": class_counts(y_train)},
            "validation": {
                "records": len(y_validation),
                "labels": class_counts(y_validation),
                "metrics": metrics(y_validation, validation_probabilities),
            },
            "test": {
                "records": len(y_test),
                "labels": class_counts(y_test),
                "metrics": metrics(y_test, test_probabilities),
            },
        },
    }
    args.output_dir.mkdir(parents=True, exist_ok=True)
    joblib.dump(
        {
            "word_vectorizer": word_vectorizer,
            "char_vectorizer": char_vectorizer,
            "classifier": classifier,
            "style_features": STYLE_FEATURE_NAMES,
            "model_version": "baseline-v1",
        },
        args.output_dir / "model.joblib",
    )
    (args.output_dir / "metrics.json").write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
