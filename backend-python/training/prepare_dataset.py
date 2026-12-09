#!/usr/bin/env python3
"""Prepare Ru-hard-detection-dataset JSON files for model training.

The script uses only the Python standard library so that dataset inspection
works before the runtime dependencies are installed. Input JSON files can be
placed anywhere below ``--raw-dir``. The original, generated and paraphrased
records sharing a source id are kept in one split to prevent source leakage.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import random
import re
import sys
from collections import Counter, defaultdict
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Any, Iterable


LABELS = {"human": 0, "ai": 1, "ai+rew": 1}
TEXT_RE = re.compile(r"\s+")


@dataclass(frozen=True, slots=True)
class Example:
    example_id: str
    group_id: str
    text: str
    label: int
    source: str
    dataset: str
    model: str
    paraphrasing_type: str
    genre: str
    source_file: str
    text_sha256: str
    word_count: int


def normalized_text(value: str) -> str:
    return TEXT_RE.sub(" ", value.replace("\u00a0", " ")).strip().casefold()


def sha256_text(value: str) -> str:
    return hashlib.sha256(normalized_text(value).encode("utf-8")).hexdigest()


def infer_genre(path: Path) -> str:
    parts = {part.casefold() for part in path.parts}
    for name in ("news", "essay", "scientific_texts", "long_sc"):
        if name in parts:
            return name
    return path.parent.name or "unknown"


def iter_records(raw_dir: Path) -> Iterable[tuple[Path, dict[str, Any]]]:
    for path in sorted(raw_dir.rglob("*.json")):
        if path.name.startswith("manifest"):
            continue
        try:
            payload = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, UnicodeDecodeError, json.JSONDecodeError) as exc:
            raise ValueError(f"cannot read {path}: {exc}") from exc
        if not isinstance(payload, list):
            raise ValueError(f"{path} must contain a JSON list")
        for index, record in enumerate(payload):
            if not isinstance(record, dict):
                raise ValueError(f"{path}[{index}] must be an object")
            yield path, record


def parse_examples(raw_dir: Path) -> tuple[list[Example], Counter[str]]:
    examples: list[Example] = []
    stats: Counter[str] = Counter()
    for path, record in iter_records(raw_dir):
        stats["records_seen"] += 1
        source = str(record.get("source", "")).strip().casefold()
        text = record.get("text")
        if source not in LABELS:
            stats["skipped_unknown_source"] += 1
            continue
        if not isinstance(text, str) or len(normalized_text(text)) < 80:
            stats["skipped_short_or_missing_text"] += 1
            continue

        raw_id = str(record.get("id", "")).strip()
        dataset = str(record.get("dataset", "")).strip() or path.parent.name
        genre = infer_genre(path)
        # id is shared by original/generated/paraphrased variants. Keeping
        # this group together prevents the model from seeing the same source
        # document in both train and test.
        group_id = f"{genre}:{dataset}:{raw_id or sha256_text(text)[:16]}"
        text_hash = sha256_text(text)
        examples.append(
            Example(
                example_id=f"{path.relative_to(raw_dir)}:{raw_id or text_hash[:16]}",
                group_id=group_id,
                text=text.strip(),
                label=LABELS[source],
                source=source,
                dataset=dataset,
                model=str(record.get("model", "")),
                paraphrasing_type=str(record.get("paraphrasing_type", "")),
                genre=genre,
                source_file=str(path.relative_to(raw_dir)),
                text_sha256=text_hash,
                word_count=len(text.split()),
            )
        )
        stats[f"source_{source}"] += 1
    return examples, stats


def deduplicate(examples: list[Example], stats: Counter[str]) -> list[Example]:
    seen_hashes: set[str] = set()
    result: list[Example] = []
    for example in examples:
        if example.text_sha256 in seen_hashes:
            stats["duplicates_removed"] += 1
            continue
        seen_hashes.add(example.text_sha256)
        result.append(example)
    return result


def shingles(text: str, width: int = 5) -> set[str]:
    normalized = re.sub(r"[^\w\s]+", " ", normalized_text(text))
    words = normalized.split()
    return {" ".join(words[index : index + width]) for index in range(len(words) - width + 1)}


def simhash(value: str) -> int:
    digest = hashlib.blake2b(value.encode("utf-8"), digest_size=8).digest()
    return int.from_bytes(digest, "big")


def near_deduplicate(
    examples: list[Example], stats: Counter[str], threshold: float = 0.98
) -> list[Example]:
    """Remove only near-identical texts using indexed 5-word shingles.

    SimHash bands narrow the candidate set; Jaccard is then calculated on the
    actual shingles. The high default threshold avoids removing texts that
    merely discuss the same topic.
    """

    kept: list[Example] = []
    kept_shingles: list[set[str]] = []
    bands: dict[tuple[int, int], list[int]] = defaultdict(list)
    for example in examples:
        current = shingles(example.text)
        if not current:
            kept.append(example)
            kept_shingles.append(current)
            continue
        fingerprint = simhash("\x1f".join(sorted(current)))
        length_bucket = max(1, len(current) // 20)
        candidates: set[int] = set()
        for band in range(4):
            band_value = (fingerprint >> (band * 16)) & 0xFFFF
            candidates.update(bands.get((length_bucket, band_value), ()))
        duplicate = False
        for candidate_index in candidates:
            previous = kept_shingles[candidate_index]
            union = len(current | previous)
            similarity = len(current & previous) / union if union else 1.0
            if similarity >= threshold:
                duplicate = True
                break
        if duplicate:
            stats["near_duplicates_removed"] += 1
            continue
        kept_index = len(kept)
        kept.append(example)
        kept_shingles.append(current)
        for band in range(4):
            band_value = (fingerprint >> (band * 16)) & 0xFFFF
            bands[(length_bucket, band_value)].append(kept_index)
    return kept


def split_by_group(
    examples: list[Example], seed: int, ratios: tuple[float, float, float]
) -> dict[str, list[Example]]:
    groups: dict[str, list[Example]] = defaultdict(list)
    for example in examples:
        groups[example.group_id].append(example)

    group_items = list(groups.items())
    random.Random(seed).shuffle(group_items)
    total = len(examples)
    targets = {
        "train": total * ratios[0],
        "validation": total * ratios[1],
        "test": total * ratios[2],
    }
    result: dict[str, list[Example]] = {name: [] for name in targets}
    counts = {name: 0 for name in targets}
    # Assign each source group to the split furthest below its target. This
    # keeps source groups intact while producing approximately requested sizes.
    for _, items in group_items:
        split = min(
            targets,
            key=lambda name: counts[name] / max(targets[name], 1),
        )
        result[split].extend(items)
        counts[split] += len(items)
    return result


def write_jsonl(path: Path, examples: list[Example]) -> None:
    with path.open("w", encoding="utf-8") as handle:
        for example in examples:
            handle.write(json.dumps(asdict(example), ensure_ascii=False) + "\n")


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--raw-dir", type=Path, required=True)
    parser.add_argument("--output-dir", type=Path, required=True)
    parser.add_argument("--seed", type=int, default=20261207)
    parser.add_argument("--train-ratio", type=float, default=0.8)
    parser.add_argument("--validation-ratio", type=float, default=0.1)
    parser.add_argument("--test-ratio", type=float, default=0.1)
    return parser


def main() -> int:
    args = build_parser().parse_args()
    ratios = (args.train_ratio, args.validation_ratio, args.test_ratio)
    if not abs(sum(ratios) - 1.0) < 1e-9:
        raise SystemExit("train/validation/test ratios must sum to 1")
    if not args.raw_dir.is_dir():
        raise SystemExit(f"raw dataset directory does not exist: {args.raw_dir}")

    examples, stats = parse_examples(args.raw_dir)
    examples = deduplicate(examples, stats)
    examples = near_deduplicate(examples, stats)
    for key in (
        "records_seen",
        "skipped_unknown_source",
        "skipped_short_or_missing_text",
        "duplicates_removed",
        "near_duplicates_removed",
    ):
        stats.setdefault(key, 0)
    if not examples:
        raise SystemExit("no usable examples found")
    splits = split_by_group(examples, args.seed, ratios)

    args.output_dir.mkdir(parents=True, exist_ok=True)
    for name, items in splits.items():
        write_jsonl(args.output_dir / f"{name}.jsonl", items)
    manifest = {
        "seed": args.seed,
        "ratios": {"train": ratios[0], "validation": ratios[1], "test": ratios[2]},
        "label_mapping": LABELS,
        "records_total": len(examples),
        "groups_total": len({example.group_id for example in examples}),
        "splits": {
            name: {
                "records": len(items),
                "groups": len({example.group_id for example in items}),
                "labels": dict(Counter(example.label for example in items)),
                "genres": dict(Counter(example.genre for example in items)),
            }
            for name, items in splits.items()
        },
        "input_stats": dict(stats),
    }
    (args.output_dir / "manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
    )
    print(json.dumps(manifest, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
