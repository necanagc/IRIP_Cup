from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Settings:
    grpc_host: str = "0.0.0.0"
    grpc_port: int = 50051
    model_path: str = "/app/models/baseline-v1/model.onnx"
    manifest_path: str = "/app/models/baseline-v1/model_manifest.json"
    max_text_bytes: int = 2 * 1024 * 1024
    max_fragments: int = 256
    min_fragment_chars: int = 80
    model_version: str = "baseline-unavailable"

    @classmethod
    def from_env(cls) -> "Settings":
        defaults = cls()
        return cls(
            grpc_host=os.getenv("GRPC_HOST", defaults.grpc_host),
            grpc_port=int(os.getenv("GRPC_PORT", str(defaults.grpc_port))),
            model_path=os.getenv("ML_MODEL_PATH", defaults.model_path),
            manifest_path=os.getenv("ML_MODEL_MANIFEST_PATH", defaults.manifest_path),
            max_text_bytes=int(
                os.getenv("ML_MAX_TEXT_BYTES", str(defaults.max_text_bytes))
            ),
            max_fragments=int(
                os.getenv("ML_MAX_FRAGMENTS", str(defaults.max_fragments))
            ),
            min_fragment_chars=int(
                os.getenv("ML_MIN_FRAGMENT_CHARS", str(defaults.min_fragment_chars))
            ),
            model_version=os.getenv("ML_MODEL_VERSION", defaults.model_version),
        )
