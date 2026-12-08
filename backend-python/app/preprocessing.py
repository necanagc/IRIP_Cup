"""Deterministic text normalization and segmentation for inference."""

from __future__ import annotations

import re
import unicodedata
from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class TextFragment:
    text: str
    start_char: int
    end_char: int


def normalize_text(text: str) -> str:
    text = unicodedata.normalize("NFC", text)
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    text = re.sub(r"[ \t]+", " ", text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text.strip()


def segment_text(
    text: str,
    *,
    min_chars: int = 80,
    max_fragments: int = 256,
    max_chars: int = 2_000,
) -> list[TextFragment]:
    """Split paragraphs and long paragraphs while preserving offsets.

    The production implementation will add the configured overlap and
    repeated-header filtering.  Keeping offsets here is part of the API
    contract used to render evidence in the UI.
    """

    normalized = normalize_text(text)
    fragments: list[TextFragment] = []
    for match in re.finditer(r"[^\n]+", normalized):
        paragraph = match.group(0).strip()
        if len(paragraph) < min_chars:
            continue
        for offset in range(0, len(paragraph), max_chars):
            chunk = paragraph[offset : offset + max_chars].strip()
            if len(chunk) < min_chars:
                continue
            start = match.start() + offset
            fragments.append(TextFragment(chunk, start, start + len(chunk)))
            if len(fragments) >= max_fragments:
                return fragments
    return fragments
