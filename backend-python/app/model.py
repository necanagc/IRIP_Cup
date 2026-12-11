from __future__ import annotations

import hashlib
import json
import math
from dataclasses import dataclass
from pathlib import Path
from typing import Any


class ModelUnavailable(RuntimeError):
    pass


@dataclass(frozen=True, slots=True)
class ModelPrediction:
    probability: float


class OnnxModelRunner:
    def __init__(self, model_path: str, manifest_path: str, version: str) -> None:
        self.model_path = Path(model_path)
        self.manifest_path = Path(manifest_path)
        self.version = version
        self._loaded = False

    @property
    def ready(self) -> bool:
        return self._loaded

    def load(self) -> None:
        if self._loaded:
            return
        if not self.model_path.is_file() or not self.manifest_path.is_file():
            raise ModelUnavailable(
                f"model artifacts are missing: {self.model_path} / {self.manifest_path}"
            )
        try:
            import joblib
            import onnxruntime as ort
            from scipy.sparse import hstack
            from training.features import stylometry

            manifest = json.loads(self.manifest_path.read_text(encoding="utf-8"))
            model_file = self.model_path.parent / manifest["model_file"]
            preprocessor_file = self.model_path.parent / manifest["preprocessor_file"]
            if model_file.resolve() != self.model_path.resolve():
                raise ValueError("manifest model_file does not match configured model path")
            if not preprocessor_file.is_file():
                raise FileNotFoundError(f"preprocessor artifact is missing: {preprocessor_file}")

            expected_version = manifest["model_version"]
            if self.version not in ("", "baseline-unavailable", expected_version):
                raise ValueError(
                    f"configured model version {self.version!r} does not match "
                    f"artifact version {expected_version!r}"
                )
            expected_hashes = manifest.get("artifacts_sha256", {})
            for name, path in (
                ("model", model_file),
                ("preprocessor", preprocessor_file),
            ):
                expected_hash = expected_hashes.get(name)
                if expected_hash and self._sha256(path) != expected_hash:
                    raise ValueError(f"{name} artifact checksum does not match manifest")

            preprocessor = joblib.load(preprocessor_file)
            if not isinstance(preprocessor, dict):
                raise ValueError("preprocessor artifact has an invalid format")
            feature_count = int(manifest["feature_count"])
            if int(preprocessor.get("feature_count", -1)) != feature_count:
                raise ValueError("preprocessor feature count does not match manifest")
            if len(preprocessor["style_features"]) != 10:
                raise ValueError("unexpected stylometric feature schema")

            session = ort.InferenceSession(
                str(model_file), providers=["CPUExecutionProvider"]
            )
            input_name = manifest["onnx"]["input_name"]
            if input_name not in {item.name for item in session.get_inputs()}:
                raise ValueError(f"ONNX model has no input named {input_name!r}")
            output_index = int(manifest["onnx"]["probability_output_index"])
            outputs = session.get_outputs()
            if output_index < 0 or output_index >= len(outputs):
                raise ValueError("ONNX probability output index is out of range")
            review_threshold = float(manifest["thresholds"]["review"])
            high_threshold = float(manifest["thresholds"]["high"])
            if not 0 <= review_threshold <= high_threshold <= 1:
                raise ValueError("model manifest thresholds are invalid")
            calibration = manifest["calibration"]
            calibration_coefficient = float(calibration["coefficient"])
            calibration_intercept = float(calibration["intercept"])
            if not math.isfinite(calibration_coefficient) or not math.isfinite(
                calibration_intercept
            ):
                raise ValueError("model manifest calibration parameters are invalid")
            if int(manifest["fragment"]["max_chars"]) <= 0:
                raise ValueError("model manifest fragment size is invalid")
            overlap_chars = int(manifest["fragment"]["overlap_chars"])
            if not 0 <= overlap_chars < int(manifest["fragment"]["max_chars"]):
                raise ValueError("model manifest fragment overlap is invalid")
        except (
            ImportError,
            OSError,
            KeyError,
            TypeError,
            ValueError,
            RuntimeError,
            json.JSONDecodeError,
        ) as exc:
            raise ModelUnavailable(f"cannot load model artifacts: {exc}") from exc

        self._manifest: dict[str, Any] = manifest
        self.version = expected_version
        self.review_threshold = review_threshold
        self.high_threshold = high_threshold
        self.calibration_coefficient = calibration_coefficient
        self.calibration_intercept = calibration_intercept
        self.confidence_margin = float(manifest.get("confidence_margin", 0.05))
        self.fragment_config = {
            "min_chars": int(manifest["fragment"]["min_chars"]),
            "max_chars": int(manifest["fragment"]["max_chars"]),
            "overlap_chars": overlap_chars,
        }
        self._preprocessor = preprocessor
        self._session = session
        self._input_name = input_name
        self._probability_output_name = outputs[output_index].name
        self._probability_class_index = 1
        self._hstack = hstack
        self._stylometry = stylometry
        self._loaded = True

    @staticmethod
    def _sha256(path: Path) -> str:
        digest = hashlib.sha256()
        with path.open("rb") as handle:
            for block in iter(lambda: handle.read(1024 * 1024), b""):
                digest.update(block)
        return digest.hexdigest()

    def predict_many(self, fragments: list[str]) -> list[ModelPrediction]:
        if not self._loaded:
            raise ModelUnavailable("model is not loaded")
        if not fragments:
            return []

        batch_size = 8
        predictions: list[ModelPrediction] = []
        try:
            for start in range(0, len(fragments), batch_size):
                batch = fragments[start : start + batch_size]
                word_matrix = self._preprocessor["word_vectorizer"].transform(batch)
                char_matrix = self._preprocessor["char_vectorizer"].transform(batch)
                style_matrix = self._stylometry(batch)
                matrix = self._hstack(
                    [word_matrix, char_matrix, style_matrix], format="csr"
                )
                if matrix.shape[1] != int(self._manifest["feature_count"]):
                    raise ValueError("inference feature count does not match model")
                output = self._session.run(
                    [self._probability_output_name],
                    {
                        self._input_name: matrix.toarray().astype(
                            "float32", copy=False
                        )
                    },
                )[0]
                if output.ndim != 2 or output.shape[1] <= self._probability_class_index:
                    raise ValueError("ONNX model returned an invalid probability tensor")
                for probability in output[:, self._probability_class_index]:
                    raw_value = float(probability)
                    if not 0 <= raw_value <= 1:
                        raise ValueError("ONNX model returned a probability outside [0, 1]")
                    clipped = min(max(raw_value, 1e-6), 1 - 1e-6)
                    logit = math.log(clipped / (1 - clipped))
                    calibrated_logit = (
                        self.calibration_coefficient * logit
                        + self.calibration_intercept
                    )
                    if calibrated_logit >= 0:
                        value = 1 / (1 + math.exp(-calibrated_logit))
                    else:
                        exp_logit = math.exp(calibrated_logit)
                        value = exp_logit / (1 + exp_logit)
                    if not 0 <= value <= 1:
                        raise ValueError("calibrator returned a probability outside [0, 1]")
                    predictions.append(ModelPrediction(value))
        except (OSError, ValueError, RuntimeError) as exc:
            raise ModelUnavailable(f"model inference failed: {exc}") from exc
        return predictions

    def predict(self, fragment: str) -> ModelPrediction:
        if not fragment.strip():
            raise ValueError("fragment must not be empty")
        predictions = self.predict_many([fragment])
        return predictions[0]
