from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path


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
        if not self.model_path.exists() or not self.manifest_path.exists():
            raise ModelUnavailable(
                f"model artifacts are missing: {self.model_path} / {self.manifest_path}"
            )
        self._loaded = True

    def predict(self, fragment: str) -> ModelPrediction:
        if not self._loaded:
            raise ModelUnavailable("model is not loaded")
        raise NotImplementedError("ONNX inference is not implemented yet")
