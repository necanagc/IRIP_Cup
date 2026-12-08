"""Runtime configuration for the local ML service.

This module intentionally has no third-party dependency yet.  It can be
replaced with pydantic-settings when the gRPC runtime is wired in.
"""

from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Settings:
    grpc_host: str = "0.0.0.0"
    grpc_port: int = 50051
    model_path: str = "/app/models/model.onnx"
    manifest_path: str = "/app/models/model_manifest.json"
    max_text_bytes: int = 2 * 1024 * 1024
    max_fragments: int = 256
    min_fragment_chars: int = 80
    model_version: str = "baseline-unavailable"

    @classmethod
    def from_env(cls) -> "Settings":
        return cls(
            grpc_host=os.getenv("GRPC_HOST", cls.grpc_host),
            grpc_port=int(os.getenv("GRPC_PORT", str(cls.grpc_port))),
            model_path=os.getenv("ML_MODEL_PATH", cls.model_path),
            manifest_path=os.getenv("ML_MODEL_MANIFEST_PATH", cls.manifest_path),
            max_text_bytes=int(os.getenv("ML_MAX_TEXT_BYTES", str(cls.max_text_bytes))),
            max_fragments=int(os.getenv("ML_MAX_FRAGMENTS", str(cls.max_fragments))),
            min_fragment_chars=int(
                os.getenv("ML_MIN_FRAGMENT_CHARS", str(cls.min_fragment_chars))
            ),
            model_version=os.getenv("ML_MODEL_VERSION", cls.model_version),
        )
