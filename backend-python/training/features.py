from __future__ import annotations

import math
import re

import numpy as np
from scipy.sparse import csr_matrix, hstack
from sklearn.feature_extraction.text import TfidfVectorizer


STYLE_FEATURE_NAMES = (
    "chars_per_word",
    "words_per_sentence",
    "sentence_length_std",
    "type_token_ratio",
    "punctuation_per_word",
    "digit_ratio",
    "uppercase_ratio",
    "paragraph_length_mean",
    "paragraph_length_std",
    "short_sentence_ratio",
)
SENTENCE_RE = re.compile(r"[^.!?\n]+")
WORD_RE = re.compile(r"[\w]+", re.UNICODE)
PUNCT_RE = re.compile(r"[^\w\s]", re.UNICODE)


def stylometry(texts: list[str]) -> csr_matrix:
    features: list[list[float]] = []
    for text in texts:
        words = WORD_RE.findall(text.casefold())
        sentences = [sentence.strip() for sentence in SENTENCE_RE.findall(text) if sentence.strip()]
        sentence_lengths = [len(WORD_RE.findall(sentence)) for sentence in sentences]
        paragraphs = [paragraph.strip() for paragraph in text.splitlines() if paragraph.strip()]
        word_count = max(len(words), 1)
        sentence_count = max(len(sentence_lengths), 1)
        mean_sentence = sum(sentence_lengths) / sentence_count
        variance = sum(
            (length - mean_sentence) ** 2 for length in sentence_lengths
        ) / sentence_count
        paragraph_lengths = [len(WORD_RE.findall(paragraph)) for paragraph in paragraphs]
        features.append(
            [
                len(text) / word_count,
                mean_sentence,
                math.sqrt(variance),
                len(set(words)) / word_count,
                len(PUNCT_RE.findall(text)) / word_count,
                sum(char.isdigit() for char in text) / max(len(text), 1),
                sum(char.isupper() for char in text) / max(len(text), 1),
                sum(paragraph_lengths) / max(len(paragraph_lengths), 1),
                float(np.std(paragraph_lengths)) if paragraph_lengths else 0.0,
                sum(length <= 7 for length in sentence_lengths) / sentence_count,
            ]
        )
    return csr_matrix(np.asarray(features, dtype=np.float32))


def make_feature_matrix(
    texts: list[str],
    word_vectorizer: TfidfVectorizer,
    char_vectorizer: TfidfVectorizer,
) -> csr_matrix:
    return hstack(
        [
            word_vectorizer.transform(texts),
            char_vectorizer.transform(texts),
            stylometry(texts),
        ],
        format="csr",
    )
