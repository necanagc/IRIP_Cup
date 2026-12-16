from __future__ import annotations

import re
import unicodedata
from dataclasses import dataclass

_CODE_SYMBOLS = frozenset("{}[];=<>*/\\|@#$~^_")
_URL_OR_PATH_RE = re.compile(
    r"^(?:https?://|www\.|ftp://|[a-zA-Z]:\\|/(?:usr|etc|var|opt|home|app|src|api)/)",
    re.IGNORECASE,
)
_CODE_PREFIX_RE = re.compile(
    r"^(?:import\s|from\s+\S+\s+import\s|package\s+\w|func\s+|def\s+\w|class\s+\w|"
    r"public\s+|private\s+|protected\s+|const\s+|let\s+|var\s+|return\b|"
    r"select\s+.+\s+from\b|insert\s+into\b|update\s+\w+\s+set\b|create\s+table\b|"
    r"alter\s+table\b|drop\s+table\b|#include\b|using\s+namespace\b|namespace\s+\w|"
    r"#!/|//|/\*|\*/|<\?xml|<!doctype|</?[a-z][\w:-]*[\s>]|"
    r"docker\s+|git\s+|npm\s+|pip\s+|python3?\s+|curl\s+)",
    re.IGNORECASE,
)
_FORMULA_LINE_RE = re.compile(
    r"^[A-Za-zА-Яа-яЁё0-9_\s()\[\]{}+\-−–—*/=<>≤≥≈≠±×·÷^.,:;∑∏∫√∞α-ωΑ-Ω]+$"
)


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


def is_code_or_noise_paragraph(paragraph: str) -> bool:
    """Return True when a paragraph looks like code, table row, URL, or formula noise."""
    trimmed = paragraph.strip()
    if not trimmed:
        return True
    if trimmed.count(" | ") >= 2:
        return True

    cyrillic = 0
    latin = 0
    digits = 0
    code_symbols = 0
    non_space = 0

    for ch in trimmed:
        if ch.isspace():
            continue
        non_space += 1
        codepoint = ord(ch)
        if 0x0400 <= codepoint <= 0x04FF or 0x0500 <= codepoint <= 0x052F:
            cyrillic += 1
        elif ("a" <= ch <= "z") or ("A" <= ch <= "Z"):
            latin += 1
        elif ch.isdigit():
            digits += 1
        elif ch in _CODE_SYMBOLS:
            code_symbols += 1

    if non_space == 0:
        return True
    total_letters = cyrillic + latin
    if total_letters == 0:
        return True

    cyrillic_ratio = cyrillic / total_letters
    code_symbol_ratio = code_symbols / non_space
    digit_ratio = digits / non_space

    if _URL_OR_PATH_RE.match(trimmed) and cyrillic < 15:
        return True
    if _CODE_PREFIX_RE.match(trimmed) and cyrillic_ratio < 0.30:
        return True
    if total_letters >= 10 and cyrillic_ratio < 0.30:
        return True
    if code_symbols >= 4 and code_symbol_ratio >= 0.12 and cyrillic_ratio < 0.65:
        return True
    if digit_ratio >= 0.45 and cyrillic < 20:
        return True
    if "=" in trimmed and cyrillic < 12 and _FORMULA_LINE_RE.match(trimmed):
        return True

    return False


def _append_windowed(
    fragments: list[TextFragment],
    normalized: str,
    start_char: int,
    end_char: int,
    *,
    min_chars: int,
    max_chars: int,
    step: int,
    max_fragments: int,
) -> bool:
    """Slice normalized[start_char:end_char] into fragments; return True if limit reached."""
    segment = normalized[start_char:end_char]
    if len(segment) < min_chars:
        return False
    for offset in range(0, len(segment), step):
        end_offset = min(offset + max_chars, len(segment))
        chunk = segment[offset:end_offset]
        trimmed = chunk.strip()
        if len(trimmed) >= min_chars:
            leading = len(chunk) - len(chunk.lstrip())
            frag_start = start_char + offset + leading
            fragments.append(TextFragment(trimmed, frag_start, frag_start + len(trimmed)))
        if len(fragments) >= max_fragments:
            return True
        if end_offset == len(segment):
            break
    return False


def segment_text(
    text: str,
    *,
    min_chars: int = 80,
    max_fragments: int = 256,
    max_chars: int = 2_000,
    overlap_chars: int = 200,
    target_chars: int = 1_200,
    filter_code: bool = True,
) -> list[TextFragment]:
    normalized = normalize_text(text)
    fragments: list[TextFragment] = []
    step = max_chars - overlap_chars
    if max_chars <= 0 or overlap_chars < 0 or step <= 0:
        raise ValueError("max_chars must be positive and greater than overlap_chars")

    effective_target = min(target_chars, max_chars) if target_chars > 0 else 0
    buf_start: int | None = None
    buf_end: int | None = None

    def flush_buffer() -> bool:
        nonlocal buf_start, buf_end
        if buf_start is None or buf_end is None:
            return False
        start, end = buf_start, buf_end
        buf_start = None
        buf_end = None
        return _append_windowed(
            fragments,
            normalized,
            start,
            end,
            min_chars=min_chars,
            max_chars=max_chars,
            step=step,
            max_fragments=max_fragments,
        )

    for match in re.finditer(r"[^\n]+", normalized):
        raw_paragraph = match.group(0)
        paragraph = raw_paragraph.strip()
        if not paragraph:
            continue
        if filter_code and is_code_or_noise_paragraph(paragraph):
            # Flush before skipping so merged slices never span across filtered noise.
            if flush_buffer():
                return fragments
            continue

        para_start = match.start() + len(raw_paragraph) - len(raw_paragraph.lstrip())
        para_end = para_start + len(paragraph)

        if effective_target <= 0:
            if _append_windowed(
                fragments,
                normalized,
                para_start,
                para_end,
                min_chars=min_chars,
                max_chars=max_chars,
                step=step,
                max_fragments=max_fragments,
            ):
                return fragments
            continue

        if len(paragraph) >= max_chars:
            if flush_buffer():
                return fragments
            if _append_windowed(
                fragments,
                normalized,
                para_start,
                para_end,
                min_chars=min_chars,
                max_chars=max_chars,
                step=step,
                max_fragments=max_fragments,
            ):
                return fragments
            continue

        if buf_start is None or buf_end is None:
            buf_start = para_start
            buf_end = para_end
            continue

        combined_len = para_end - buf_start
        current_len = buf_end - buf_start
        if combined_len <= effective_target or (
            current_len < min_chars and combined_len <= max_chars
        ):
            buf_end = para_end
        else:
            if flush_buffer():
                return fragments
            buf_start = para_start
            buf_end = para_end

    flush_buffer()
    return fragments
