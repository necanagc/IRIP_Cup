"""Application service combining preprocessing and model inference."""

from __future__ import annotations

import time

from .config import Settings
from .model import ModelUnavailable, OnnxModelRunner
from .preprocessing import segment_text
from .schemas import AnalysisStatus, AnalyzeRequest, AnalyzeResponse


class Analyzer:
    def __init__(self, settings: Settings, runner: OnnxModelRunner) -> None:
        self.settings = settings
        self.runner = runner

    def analyze(self, request: AnalyzeRequest) -> AnalyzeResponse:
        started = time.monotonic()
        if not request.request_id or not request.text:
            return AnalyzeResponse(
                status=AnalysisStatus.INVALID_ARGUMENT,
                model_version=self.runner.version,
                message="request_id and text are required",
            )
        if len(request.text.encode("utf-8")) > self.settings.max_text_bytes:
            return AnalyzeResponse(
                status=AnalysisStatus.INVALID_ARGUMENT,
                model_version=self.runner.version,
                message="text exceeds configured size limit",
            )

        fragments = segment_text(
            request.text,
            min_chars=self.settings.min_fragment_chars,
            max_fragments=self.settings.max_fragments,
        )
        if len(fragments) < 3:
            return AnalyzeResponse(
                status=AnalysisStatus.INSUFFICIENT_TEXT,
                model_version=self.runner.version,
                analyzed_chars=len(request.text),
                analyzed_fragments=len(fragments),
                message="at least three sufficiently long fragments are required",
            )
        try:
            self.runner.predict(fragments[0].text)
        except ModelUnavailable as exc:
            return AnalyzeResponse(
                status=AnalysisStatus.MODEL_UNAVAILABLE,
                model_version=self.runner.version,
                analyzed_chars=len(request.text),
                analyzed_fragments=len(fragments),
                inference_ms=int((time.monotonic() - started) * 1000),
                message=str(exc),
            )
        except NotImplementedError as exc:
            return AnalyzeResponse(
                status=AnalysisStatus.MODEL_UNAVAILABLE,
                model_version=self.runner.version,
                analyzed_chars=len(request.text),
                analyzed_fragments=len(fragments),
                inference_ms=int((time.monotonic() - started) * 1000),
                message=str(exc),
            )
        raise AssertionError("prediction aggregation is not implemented")
