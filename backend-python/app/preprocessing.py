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
    overlap_chars: int = 200,
) -> list[TextFragment]:
    normalized = normalize_text(text)
    fragments: list[TextFragment] = []
    step = max_chars - overlap_chars
    if max_chars <= 0 or overlap_chars < 0 or step <= 0:
        raise ValueError("max_chars must be positive and greater than overlap_chars")

    for match in re.finditer(r"[^\n]+", normalized):
        raw_paragraph = match.group(0)
        paragraph = raw_paragraph.strip()
        paragraph_start = match.start() + len(raw_paragraph) - len(raw_paragraph.lstrip())
        if len(paragraph) < min_chars:
            continue
        for offset in range(0, len(paragraph), step):
            end_offset = min(offset + max_chars, len(paragraph))
            chunk = paragraph[offset:end_offset]
            trimmed = chunk.strip()
            if len(trimmed) >= min_chars:
                leading = len(chunk) - len(chunk.lstrip())
                start = paragraph_start + offset + leading
                fragments.append(TextFragment(trimmed, start, start + len(trimmed)))
            if len(fragments) >= max_fragments:
                return fragments
            if end_offset == len(paragraph):
                break
    return fragments
