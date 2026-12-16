from __future__ import annotations

import os
import unittest
from unittest import mock

from app.analyzer import Analyzer
from app.config import Settings
from app.model import ModelPrediction
from app.preprocessing import is_code_or_noise_paragraph, normalize_text, segment_text
from app.schemas import AnalysisStatus, AnalyzeRequest


class FakeRunner:
    version = "test-v1"
    review_threshold = 0.6
    high_threshold = 0.8
    confidence_margin = 0.01

    def __init__(self, probabilities: list[float]) -> None:
        self.probabilities = probabilities

    def predict_many(self, fragments: list[str]) -> list[ModelPrediction]:
        if len(fragments) != len(self.probabilities):
            raise AssertionError("unexpected fragment count")
        return [ModelPrediction(value) for value in self.probabilities]


class SegmentTextTests(unittest.TestCase):
    def test_offsets_point_to_exact_quote_after_normalization(self) -> None:
        text = "  " + ("слово " * 400) + "\n"
        normalized = normalize_text(text)

        fragments = segment_text(text, max_chars=500, overlap_chars=50)

        self.assertGreaterEqual(len(fragments), 2)
        for fragment in fragments:
            self.assertEqual(
                normalized[fragment.start_char : fragment.end_char], fragment.text
            )
        self.assertLess(fragments[1].start_char, fragments[0].end_char)

    def test_invalid_overlap_is_rejected(self) -> None:
        with self.assertRaises(ValueError):
            segment_text("long enough text", max_chars=100, overlap_chars=100)

    def test_code_and_table_noise_are_filtered_without_breaking_offsets(self) -> None:
        self.assertTrue(
            is_code_or_noise_paragraph(
                "def predict(x): return {'score': float(x)} # compute probability"
            )
        )
        self.assertTrue(
            is_code_or_noise_paragraph(
                "SELECT id, status FROM submissions WHERE status = 'done' ORDER BY id;"
            )
        )
        self.assertTrue(
            is_code_or_noise_paragraph("Параметр | Значение | Комментарий | Единица")
        )
        self.assertFalse(
            is_code_or_noise_paragraph(
                "В данном разделе описывается интеграция PostgreSQL и gRPC для проверки работ."
            )
        )

        text = "\n\n".join(
            [
                "Первый связный абзац текста работы, описывающий постановку задачи и выбранные методы исследования.",
                "func main() { http.ListenAndServe(\":8080\", nil); fmt.Println(\"ok\") }",
                "Второй связный абзац текста работы, раскрывающий архитектуру решения и результаты экспериментов.",
            ]
        )
        normalized = normalize_text(text)
        fragments = segment_text(text, min_chars=80, target_chars=1200)

        self.assertEqual(len(fragments), 2)
        for fragment in fragments:
            self.assertNotIn("ListenAndServe", fragment.text)
            self.assertEqual(
                normalized[fragment.start_char : fragment.end_char], fragment.text
            )

    def test_short_adjacent_paragraphs_merge_with_exact_offsets(self) -> None:
        paragraphs = [
            f"Абзац {index}. " + ("Подробное описание метода исследования и полученных результатов. " * 3)
            for index in range(4)
        ]
        text = "\n\n".join(paragraphs)
        normalized = normalize_text(text)

        fragments = segment_text(text, min_chars=80, target_chars=500, max_chars=2000)

        self.assertEqual(len(fragments), 2)
        for fragment in fragments:
            self.assertEqual(
                normalized[fragment.start_char : fragment.end_char], fragment.text
            )


class AnalyzerTests(unittest.TestCase):
    def setUp(self) -> None:
        self.text = "\n\n".join(
            [f"Абзац {index}. " + ("Это достаточно длинный связный текст курсовой работы. " * 22) for index in range(3)]
        )

    def test_returns_document_score_and_ranked_evidence(self) -> None:
        fragments = segment_text(self.text, min_chars=80)
        probabilities = [0.2, 0.7, 0.9][: len(fragments)]
        analyzer = Analyzer(Settings(), FakeRunner(probabilities))

        response = analyzer.analyze(AnalyzeRequest(request_id="r1", text=self.text))

        self.assertEqual(response.status, AnalysisStatus.OK)
        self.assertAlmostEqual(
            response.ai_probability, sum(probabilities) / len(probabilities)
        )
        self.assertEqual(response.analyzed_fragments, len(fragments))
        self.assertEqual(response.evidence[0].ai_probability, max(probabilities))
        for span in response.evidence:
            self.assertEqual(
                normalize_text(self.text)[span.start_char : span.end_char], span.quote
            )

    def test_short_document_is_rejected_before_inference(self) -> None:
        analyzer = Analyzer(Settings(), FakeRunner([]))

        response = analyzer.analyze(
            AnalyzeRequest(request_id="r2", text="short text")
        )

        self.assertEqual(response.status, AnalysisStatus.INSUFFICIENT_TEXT)

    def test_requested_model_version_must_match_loaded_model(self) -> None:
        analyzer = Analyzer(Settings(), FakeRunner([]))

        response = analyzer.analyze(
            AnalyzeRequest(
                request_id="r3",
                text=self.text,
                model_version="different-version",
            )
        )

        self.assertEqual(response.status, AnalysisStatus.MODEL_UNAVAILABLE)
        self.assertIn("different-version", response.message)


class SettingsTests(unittest.TestCase):
    def test_from_env_uses_dataclass_defaults(self) -> None:
        with mock.patch.dict(os.environ, {}, clear=True):
            settings = Settings.from_env()

        self.assertEqual(settings.grpc_host, "0.0.0.0")
        self.assertEqual(settings.grpc_port, 50051)
        self.assertEqual(settings.max_text_bytes, 2 * 1024 * 1024)
        self.assertEqual(settings.max_fragments, 256)
        self.assertEqual(settings.min_fragment_chars, 80)
        self.assertEqual(settings.model_version, "baseline-unavailable")

    def test_from_env_applies_overrides(self) -> None:
        env = {
            "GRPC_HOST": "127.0.0.1",
            "GRPC_PORT": "50052",
            "ML_MAX_TEXT_BYTES": "1024",
            "ML_MODEL_VERSION": "v2",
        }
        with mock.patch.dict(os.environ, env, clear=True):
            settings = Settings.from_env()

        self.assertEqual(settings.grpc_host, "127.0.0.1")
        self.assertEqual(settings.grpc_port, 50052)
        self.assertEqual(settings.max_text_bytes, 1024)
        self.assertEqual(settings.model_version, "v2")


if __name__ == "__main__":
    unittest.main()
