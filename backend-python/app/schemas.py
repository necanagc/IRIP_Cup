from __future__ import annotations

from dataclasses import dataclass, field
from enum import StrEnum


class AnalysisStatus(StrEnum):
    OK = "OK"
    INSUFFICIENT_TEXT = "INSUFFICIENT_TEXT"
    INVALID_ARGUMENT = "INVALID_ARGUMENT"
    MODEL_UNAVAILABLE = "MODEL_UNAVAILABLE"
    INTERNAL = "INTERNAL"


class AiBand(StrEnum):
    LOW = "low"
    REVIEW = "review"
    HIGH = "high"


class AiConfidence(StrEnum):
    LOW = "low"
    NORMAL = "normal"


@dataclass(frozen=True, slots=True)
class AnalyzeRequest:
    request_id: str
    text: str
    language: str = "ru"
    model_version: str = ""


@dataclass(frozen=True, slots=True)
class EvidenceSpan:
    start_char: int
    end_char: int
    quote: str
    ai_probability: float


@dataclass(frozen=True, slots=True)
class AnalyzeResponse:
    status: AnalysisStatus
    model_version: str
    ai_probability: float | None = None
    band: AiBand | None = None
    confidence: AiConfidence | None = None
    analyzed_chars: int = 0
    analyzed_fragments: int = 0
    inference_ms: int = 0
    evidence: list[EvidenceSpan] = field(default_factory=list)
    message: str = ""
