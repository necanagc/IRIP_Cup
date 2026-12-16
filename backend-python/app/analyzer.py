from __future__ import annotations

import time

from .config import Settings
from .model import ModelUnavailable, OnnxModelRunner
from .preprocessing import segment_text
from .schemas import (
    AiBand,
    AiConfidence,
    AnalysisStatus,
    AnalyzeRequest,
    AnalyzeResponse,
    EvidenceSpan,
)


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
        if request.model_version and request.model_version != self.runner.version:
            return AnalyzeResponse(
                status=AnalysisStatus.MODEL_UNAVAILABLE,
                model_version=self.runner.version,
                message=(
                    f"requested model version {request.model_version!r} is not loaded"
                ),
            )

        fragments = segment_text(
            request.text,
            max_fragments=self.settings.max_fragments,
            **getattr(
                self.runner,
                "fragment_config",
                {"min_chars": self.settings.min_fragment_chars},
            ),
        )
        total_words = sum(len(fragment.text.split()) for fragment in fragments)
        if not fragments or (len(fragments) < 3 and total_words < 150):
            return AnalyzeResponse(
                status=AnalysisStatus.INSUFFICIENT_TEXT,
                model_version=self.runner.version,
                analyzed_chars=len(request.text),
                analyzed_fragments=len(fragments),
                message="at least three sufficiently long fragments or 150 words are required",
            )
        try:
            predictions = self.runner.predict_many([fragment.text for fragment in fragments])
        except ModelUnavailable as exc:
            return AnalyzeResponse(
                status=AnalysisStatus.MODEL_UNAVAILABLE,
                model_version=self.runner.version,
                analyzed_chars=len(request.text),
                analyzed_fragments=len(fragments),
                inference_ms=int((time.monotonic() - started) * 1000),
                message=str(exc),
            )
        if len(predictions) != len(fragments):
            raise RuntimeError("model returned a different number of fragment scores")

        probability = sum(item.probability for item in predictions) / len(predictions)
        if probability >= self.runner.high_threshold:
            band = AiBand.HIGH
        elif probability >= self.runner.review_threshold:
            band = AiBand.REVIEW
        else:
            band = AiBand.LOW

        near_threshold = any(
            abs(probability - threshold) <= self.runner.confidence_margin
            for threshold in (self.runner.review_threshold, self.runner.high_threshold)
        )
        confidence = (
            AiConfidence.LOW
            if (len(fragments) < 3 and total_words < 300) or near_threshold
            else AiConfidence.NORMAL
        )
        evidence = self._top_evidence(fragments, predictions)
        return AnalyzeResponse(
            status=AnalysisStatus.OK,
            model_version=self.runner.version,
            ai_probability=probability,
            band=band,
            confidence=confidence,
            analyzed_chars=len(request.text),
            analyzed_fragments=len(fragments),
            inference_ms=int((time.monotonic() - started) * 1000),
            evidence=evidence,
        )

    @staticmethod
    def _top_evidence(fragments, predictions, limit: int = 5) -> list[EvidenceSpan]:
        ranked = sorted(
            zip(fragments, predictions, strict=True),
            key=lambda item: item[1].probability,
            reverse=True,
        )
        selected: list[EvidenceSpan] = []
        for fragment, prediction in ranked:
            if any(
                fragment.start_char < span.end_char
                and fragment.end_char > span.start_char
                for span in selected
            ):
                continue
            selected.append(
                EvidenceSpan(
                    start_char=fragment.start_char,
                    end_char=fragment.end_char,
                    quote=fragment.text,
                    ai_probability=prediction.probability,
                )
            )
            if len(selected) == limit:
                break
        return selected
