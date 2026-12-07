"""Model runner boundary.

The ONNX implementation is deliberately a stub until the training artifact
and its feature manifest are committed.  Keeping this boundary now lets the
analyzer and gRPC layer remain stable while the baseline is trained.
"""

from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path


class ModelUnavailable(RuntimeError):
    """Raised when the model artifact cannot be loaded."""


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
        # TODO(ml): load onnxruntime session and validate manifest feature hash.
        if not self.model_path.exists() or not self.manifest_path.exists():
            raise ModelUnavailable(
                f"model artifacts are missing: {self.model_path} / {self.manifest_path}"
            )
        self._loaded = True

    def predict(self, fragment: str) -> ModelPrediction:
        if not self._loaded:
            raise ModelUnavailable("model is not loaded")
        # TODO(ml): compute features, run ONNX, and apply calibrated probability.
        raise NotImplementedError("ONNX inference is not implemented yet")
