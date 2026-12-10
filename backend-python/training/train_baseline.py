#!/usr/bin/env python3
"""Train, evaluate, and export the sparse TF-IDF AI-text baseline."""

from __future__ import annotations

import argparse
import hashlib
import importlib.metadata
import json
import platform
import random
from collections import Counter
from pathlib import Path
from typing import Any

import joblib
import numpy as np
from scipy.sparse import hstack
from sklearn.feature_extraction.text import TfidfVectorizer
from sklearn.linear_model import LogisticRegression
from sklearn.metrics import (
    accuracy_score,
    average_precision_score,
    brier_score_loss,
    confusion_matrix,
    f1_score,
    precision_recall_curve,
    precision_score,
    recall_score,
    roc_auc_score,
)

from app.preprocessing import segment_text
from training.features import STYLE_FEATURE_NAMES, make_feature_matrix, stylometry


def load_split(path: Path) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    with path.open(encoding="utf-8") as handle:
        for line_number, line in enumerate(handle, 1):
            if not line.strip():
                continue
            try:
                row = json.loads(line)
            except json.JSONDecodeError as exc:
                raise ValueError(f"invalid JSON in {path}:{line_number}: {exc}") from exc
            if (
                not isinstance(row, dict)
                or not isinstance(row.get("text"), str)
                or row.get("label") not in (0, 1)
            ):
                raise ValueError(f"invalid text/label in {path}:{line_number}")
            rows.append(row)
    if not rows:
        raise ValueError(f"empty split: {path}")
    return rows


def class_counts(labels: np.ndarray) -> dict[str, int]:
    return {
        str(label): int(count)
        for label, count in sorted(Counter(labels.tolist()).items())
    }


def expand_documents(
    rows: list[dict[str, Any]],
) -> tuple[list[str], np.ndarray, np.ndarray]:
    texts: list[str] = []
    labels: list[int] = []
    document_ids: list[int] = []
    for document_id, row in enumerate(rows):
        fragments = segment_text(row["text"], min_chars=80, max_fragments=256)
        if not fragments:
            raise ValueError(
                f"document {row.get('example_id', document_id)} produced no usable fragments"
            )
        for fragment in fragments:
            texts.append(fragment.text)
            labels.append(int(row["label"]))
            document_ids.append(document_id)
    return (
        texts,
        np.asarray(labels, dtype=np.int64),
        np.asarray(document_ids, dtype=np.int64),
    )


def aggregate_documents(
    probabilities: np.ndarray, document_ids: np.ndarray, document_count: int
) -> np.ndarray:
    totals = np.bincount(document_ids, weights=probabilities, minlength=document_count)
    counts = np.bincount(document_ids, minlength=document_count)
    if np.any(counts == 0):
        raise ValueError("one or more documents have no fragment predictions")
    return totals / counts


def document_labels(rows: list[dict[str, Any]]) -> np.ndarray:
    return np.asarray([int(row["label"]) for row in rows], dtype=np.int64)


def choose_threshold(
    labels: np.ndarray, probabilities: np.ndarray, target_precision: float
) -> tuple[float, bool]:
    precisions, _, thresholds = precision_recall_curve(labels, probabilities)
    eligible = np.flatnonzero(precisions[:-1] >= target_precision)
    if not len(eligible):
        return 1.0, False
    return float(thresholds[eligible[0]]), True


def split_calibration_groups(
    rows: list[dict[str, Any]], seed: int
) -> tuple[np.ndarray, np.ndarray]:
    groups: dict[str, list[int]] = {}
    for index, row in enumerate(rows):
        group_id = str(row.get("group_id") or row.get("example_id") or index)
        groups.setdefault(group_id, []).append(index)
    if len(groups) < 4:
        raise ValueError("validation split needs at least four independent groups")

    group_ids = sorted(groups)
    random.Random(seed).shuffle(group_ids)
    calibration_group_ids = set(group_ids[: len(group_ids) // 2])
    calibration_indices = np.asarray(
        [
            index
            for group_id, indices in groups.items()
            if group_id in calibration_group_ids
            for index in indices
        ],
        dtype=np.int64,
    )
    threshold_indices = np.asarray(
        [
            index
            for group_id, indices in groups.items()
            if group_id not in calibration_group_ids
            for index in indices
        ],
        dtype=np.int64,
    )
    return calibration_indices, threshold_indices


def fit_probability_calibrator(
    labels: np.ndarray, probabilities: np.ndarray
) -> tuple[np.ndarray, float, float]:
    if len(np.unique(labels)) < 2:
        raise ValueError("calibration subset must contain both labels")
    clipped = np.clip(probabilities, 1e-6, 1 - 1e-6)
    logits = np.log(clipped / (1 - clipped)).reshape(-1, 1)
    calibrator = LogisticRegression(solver="lbfgs", max_iter=1_000)
    calibrator.fit(logits, labels)
    coefficient = float(calibrator.coef_[0, 0])
    intercept = float(calibrator.intercept_[0])
    calibrated = calibrator.predict_proba(logits)[:, 1]
    return calibrated, coefficient, intercept


def metrics(
    labels: np.ndarray, probabilities: np.ndarray, threshold: float
) -> dict[str, Any]:
    predictions = (probabilities >= threshold).astype(np.int64)
    matrix = confusion_matrix(labels, predictions, labels=[0, 1])
    true_negatives, false_positives, _, _ = matrix.ravel()
    return {
        "threshold": threshold,
        "accuracy": float(accuracy_score(labels, predictions)),
        "precision": float(precision_score(labels, predictions, zero_division=0)),
        "recall": float(recall_score(labels, predictions, zero_division=0)),
        "f1": float(f1_score(labels, predictions, zero_division=0)),
        "brier": float(brier_score_loss(labels, probabilities)),
        "false_positive_rate": float(
            false_positives / max(true_negatives + false_positives, 1)
        ),
        "roc_auc": (
            float(roc_auc_score(labels, probabilities))
            if len(np.unique(labels)) == 2
            else None
        ),
        "average_precision": (
            float(average_precision_score(labels, probabilities))
            if len(np.unique(labels)) == 2
            else None
        ),
        "confusion_matrix": {
            "labels": ["human", "ai"],
            "rows_true_columns_predicted": matrix.tolist(),
        },
    }


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--data-dir", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=20261207)
    parser.add_argument("--max-features", type=int, default=100_000)
    parser.add_argument("--review-precision", type=float, default=0.80)
    parser.add_argument("--high-precision", type=float, default=0.95)
    parser.add_argument("--version", default="baseline-v1")
    parser.add_argument("--batch-size", type=int, default=8)
    parser.add_argument(
        "--metrics-only",
        action="store_true",
        help="evaluate and save the joblib baseline without exporting ONNX",
    )
    return parser


def data_sha256(data_dir: Path) -> str:
    digest = hashlib.sha256()
    for name in ("train.jsonl", "validation.jsonl", "test.jsonl", "manifest.json"):
        path = data_dir / name
        if not path.is_file():
            raise ValueError(f"required dataset file is missing: {path}")
        digest.update(name.encode("utf-8"))
        with path.open("rb") as handle:
            for block in iter(lambda: handle.read(1024 * 1024), b""):
                digest.update(block)
    return digest.hexdigest()


def predict_in_batches(
    classifier: LogisticRegression,
    texts: list[str],
    *,
    word_vectorizer: TfidfVectorizer,
    char_vectorizer: TfidfVectorizer,
    batch_size: int,
) -> np.ndarray:
    results: list[np.ndarray] = []
    for start in range(0, len(texts), batch_size):
        batch = texts[start : start + batch_size]
        matrix = make_feature_matrix(batch, word_vectorizer, char_vectorizer)
        results.append(classifier.predict_proba(matrix)[:, 1])
    return np.concatenate(results) if results else np.empty(0, dtype=np.float64)


def export_classifier(
    classifier: LogisticRegression,
    feature_count: int,
    path: Path,
    *,
    batch_size: int,
) -> None:
    try:
        from onnx import TensorProto
        from skl2onnx import convert_sklearn
        from skl2onnx.common.data_types import FloatTensorType
        import onnxruntime as ort
    except ImportError as exc:
        raise RuntimeError(
            "ONNX export requires onnx, onnxruntime, and skl2onnx from "
            "backend-python/training/requirements.txt"
        ) from exc

    model = convert_sklearn(
        classifier,
        initial_types=[("features", FloatTensorType([None, feature_count]))],
        options={id(classifier): {"zipmap": False}},
        target_opset=17,
    )
    model.ir_version = min(model.ir_version, 10)
    model.graph.input[0].type.tensor_type.elem_type = TensorProto.FLOAT
    path.write_bytes(model.SerializeToString())
    session = ort.InferenceSession(str(path), providers=["CPUExecutionProvider"])
    if session.get_inputs()[0].name != "features":
        raise RuntimeError("exported ONNX input name is not 'features'")
    if batch_size <= 0:
        raise ValueError("batch-size must be positive")


def verify_onnx_parity(
    classifier: LogisticRegression,
    word_vectorizer: TfidfVectorizer,
    char_vectorizer: TfidfVectorizer,
    texts: list[str],
    model_path: Path,
    *,
    batch_size: int,
) -> float:
    import onnxruntime as ort

    session = ort.InferenceSession(str(model_path), providers=["CPUExecutionProvider"])
    input_name = session.get_inputs()[0].name
    output_names = [output.name for output in session.get_outputs()]
    probability_name = output_names[-1]
    max_error = 0.0
    for start in range(0, min(len(texts), 32), batch_size):
        batch = texts[start : min(start + batch_size, 32)]
        matrix = make_feature_matrix(batch, word_vectorizer, char_vectorizer)
        expected = classifier.predict_proba(matrix)[:, 1]
        actual = np.asarray(
            session.run(
                [probability_name],
                {input_name: matrix.toarray().astype(np.float32, copy=False)},
            )[0]
        )
        if actual.ndim == 2:
            actual = actual[:, 1]
        max_error = max(max_error, float(np.max(np.abs(expected - actual))))
    if max_error > 1e-5:
        raise RuntimeError(f"ONNX parity check failed (max error {max_error:.8g})")
    return max_error


def main() -> int:
    args = build_parser().parse_args()
    if args.batch_size <= 0:
        raise SystemExit("--batch-size must be positive")
    if not 0 <= args.review_precision <= args.high_precision <= 1:
        raise SystemExit("precision targets must satisfy 0 <= review <= high <= 1")
    if args.max_features <= 0:
        raise SystemExit("--max-features must be positive")

    train_rows = load_split(args.data_dir / "train.jsonl")
    validation_rows = load_split(args.data_dir / "validation.jsonl")
    test_rows = load_split(args.data_dir / "test.jsonl")
    splits = {
        "train": train_rows,
        "validation": validation_rows,
        "test": test_rows,
    }
    for name, rows in splits.items():
        labels = document_labels(rows)
        if len(np.unique(labels)) < 2:
            raise SystemExit(f"{name} split must contain both labels")

    train_texts, y_train, _ = expand_documents(train_rows)
    validation_texts, _, validation_document_ids = expand_documents(
        validation_rows
    )
    test_texts, _, test_document_ids = expand_documents(test_rows)
    if len(np.unique(y_train)) < 2:
        raise SystemExit("train fragments must contain both labels")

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
    train_word = word_vectorizer.fit_transform(train_texts)
    train_char = char_vectorizer.fit_transform(train_texts)
    train_matrix = hstack([train_word, train_char, stylometry(train_texts)], format="csr")

    classifier = LogisticRegression(
        max_iter=1_000,
        class_weight="balanced",
        random_state=args.seed,
        solver="liblinear",
    )
    classifier.fit(train_matrix, y_train)

    validation_fragment_probabilities = predict_in_batches(
        classifier,
        validation_texts,
        word_vectorizer=word_vectorizer,
        char_vectorizer=char_vectorizer,
        batch_size=args.batch_size,
    )
    validation_raw_probabilities = aggregate_documents(
        validation_fragment_probabilities,
        validation_document_ids,
        len(validation_rows),
    )
    validation_labels = document_labels(validation_rows)
    calibration_indices, threshold_indices = split_calibration_groups(
        validation_rows, args.seed
    )
    _, calibration_coefficient, calibration_intercept = fit_probability_calibrator(
        validation_labels[calibration_indices],
        validation_raw_probabilities[calibration_indices],
    )
    clipped_validation = np.clip(validation_raw_probabilities, 1e-6, 1 - 1e-6)
    validation_logits = np.log(clipped_validation / (1 - clipped_validation))
    validation_probabilities = 1 / (
        1
        + np.exp(
            -(
                calibration_coefficient * validation_logits
                + calibration_intercept
            )
        )
    )
    threshold_labels = validation_labels[threshold_indices]
    threshold_probabilities = validation_probabilities[threshold_indices]
    review_threshold, review_target_met = choose_threshold(
        threshold_labels, threshold_probabilities, args.review_precision
    )
    high_threshold, high_target_met = choose_threshold(
        threshold_labels, threshold_probabilities, args.high_precision
    )
    high_threshold = max(high_threshold, review_threshold)
    high_target_met = (
        high_target_met
        and metrics(threshold_labels, threshold_probabilities, high_threshold)["precision"]
        >= args.high_precision
    )

    test_fragment_probabilities = predict_in_batches(
        classifier,
        test_texts,
        word_vectorizer=word_vectorizer,
        char_vectorizer=char_vectorizer,
        batch_size=args.batch_size,
    )
    test_probabilities = aggregate_documents(
        test_fragment_probabilities, test_document_ids, len(test_rows)
    )
    clipped_test = np.clip(test_probabilities, 1e-6, 1 - 1e-6)
    test_logits = np.log(clipped_test / (1 - clipped_test))
    test_probabilities = 1 / (
        1
        + np.exp(
            -(
                calibration_coefficient * test_logits
                + calibration_intercept
            )
        )
    )
    test_labels = document_labels(test_rows)
    baseline_threshold = 0.5
    report = {
        "model_type": "tfidf_word_char_plus_stylometry_logistic_regression",
        "version": args.version,
        "seed": args.seed,
        "feature_count": int(train_matrix.shape[1]),
        "style_features": list(STYLE_FEATURE_NAMES),
        "document_aggregation": "mean_fragment_probability",
        "probability_calibration": "platt_scaling_on_validation_groups",
        "calibration_groups": {
            "fit_documents": int(len(calibration_indices)),
            "threshold_documents": int(len(threshold_indices)),
            "fit_groups": len(
                {
                    str(validation_rows[index].get("group_id") or index)
                    for index in calibration_indices
                }
            ),
            "threshold_groups": len(
                {
                    str(validation_rows[index].get("group_id") or index)
                    for index in threshold_indices
                }
            ),
        },
        "threshold_selection": {
            "method": "lowest validation threshold meeting target precision",
            "review_target_precision": args.review_precision,
            "review_target_met": review_target_met,
            "high_target_precision": args.high_precision,
            "high_target_met": high_target_met,
        },
        "splits": {
            "train": {
                "documents": len(train_rows),
                "fragments": len(train_texts),
                "labels": class_counts(document_labels(train_rows)),
            },
            "validation": {
                "documents": len(validation_rows),
                "fragments": len(validation_texts),
                "labels": class_counts(validation_labels),
                "calibration_fit": {
                    "documents": int(len(calibration_indices)),
                    "labels": class_counts(validation_labels[calibration_indices]),
                },
                "threshold_selection": {
                    "documents": int(len(threshold_indices)),
                    "labels": class_counts(threshold_labels),
                },
                "metrics_at_0_5": metrics(
                    threshold_labels,
                    threshold_probabilities,
                    baseline_threshold,
                ),
                "metrics_at_review": metrics(
                    threshold_labels,
                    threshold_probabilities,
                    review_threshold,
                ),
                "metrics_at_high": metrics(
                    threshold_labels,
                    threshold_probabilities,
                    high_threshold,
                ),
            },
            "test": {
                "documents": len(test_rows),
                "fragments": len(test_texts),
                "labels": class_counts(test_labels),
                "metrics_at_0_5": metrics(
                    test_labels, test_probabilities, baseline_threshold
                ),
                "metrics_at_review": metrics(
                    test_labels, test_probabilities, review_threshold
                ),
                "metrics_at_high": metrics(
                    test_labels, test_probabilities, high_threshold
                ),
            },
        },
    }

    args.output_dir.mkdir(parents=True, exist_ok=True)
    preprocessor_path = args.output_dir / "preprocessor.joblib"
    joblib.dump(
        {
            "word_vectorizer": word_vectorizer,
            "char_vectorizer": char_vectorizer,
            "style_features": STYLE_FEATURE_NAMES,
            "feature_count": int(train_matrix.shape[1]),
        },
        preprocessor_path,
    )
    joblib.dump(classifier, args.output_dir / "classifier.joblib")
    metrics_path = args.output_dir / "metrics.json"
    metrics_path.write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )

    if args.metrics_only:
        report["artifacts"] = {
            "classifier": "classifier.joblib",
            "preprocessor": preprocessor_path.name,
            "metrics": metrics_path.name,
        }
        print(json.dumps(report, ensure_ascii=False, indent=2))
        return 0

    model_path = args.output_dir / "model.onnx"
    export_classifier(
        classifier, int(train_matrix.shape[1]), model_path, batch_size=args.batch_size
    )
    parity_error = verify_onnx_parity(
        classifier,
        word_vectorizer,
        char_vectorizer,
        test_texts,
        model_path,
        batch_size=args.batch_size,
    )
    dataset_hash = data_sha256(args.data_dir)
    package_versions = {
        package: importlib.metadata.version(package)
        for package in ("numpy", "scipy", "scikit-learn", "onnx", "onnxruntime", "skl2onnx")
    }
    manifest = {
        "model_version": args.version,
        "model_type": report["model_type"],
        "model_file": model_path.name,
        "preprocessor_file": preprocessor_path.name,
        "metrics_file": metrics_path.name,
        "dataset_sha256": dataset_hash,
        "python_version": platform.python_version(),
        "package_versions": package_versions,
        "feature_count": int(train_matrix.shape[1]),
        "style_features": list(STYLE_FEATURE_NAMES),
        "fragment": {
            "min_chars": 80,
            "max_chars": 2000,
            "overlap_chars": 200,
            "document_aggregation": "mean_fragment_probability",
        },
        "thresholds": {
            "review": review_threshold,
            "high": high_threshold,
            "selection": report["threshold_selection"],
        },
        "calibration": {
            "method": "platt_scaling_on_logit_probability",
            "coefficient": calibration_coefficient,
            "intercept": calibration_intercept,
        },
        "onnx": {
            "input_name": "features",
            "probability_output_index": 1,
            "parity_max_abs_error": parity_error,
        },
        "seed": args.seed,
        "metrics_file_sha256": hashlib.sha256(metrics_path.read_bytes()).hexdigest(),
        "artifacts_sha256": {
            "model": hashlib.sha256(model_path.read_bytes()).hexdigest(),
            "preprocessor": hashlib.sha256(preprocessor_path.read_bytes()).hexdigest(),
        },
    }
    manifest_path = args.output_dir / "model_manifest.json"
    manifest_path.write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    report["artifacts"] = {
        "model": model_path.name,
        "preprocessor": preprocessor_path.name,
        "manifest": manifest_path.name,
        "metrics": metrics_path.name,
        "dataset_sha256": dataset_hash,
        "onnx_parity_max_abs_error": parity_error,
    }
    print(json.dumps(report, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
