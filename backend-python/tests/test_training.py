from __future__ import annotations

import unittest

import numpy as np

from training.train_baseline import (
    aggregate_documents,
    choose_threshold,
    fit_probability_calibrator,
    metrics,
    split_calibration_groups,
)


class TrainingMetricTests(unittest.TestCase):
    def test_aggregate_documents_averages_fragment_scores(self) -> None:
        result = aggregate_documents(
            np.asarray([0.2, 0.8, 0.4]),
            np.asarray([0, 0, 1]),
            document_count=2,
        )

        np.testing.assert_allclose(result, [0.5, 0.4])

    def test_threshold_uses_validation_precision_target(self) -> None:
        threshold, target_met = choose_threshold(
            np.asarray([0, 1, 0, 1]),
            np.asarray([0.1, 0.7, 0.4, 0.9]),
            target_precision=1.0,
        )

        self.assertTrue(target_met)
        self.assertGreaterEqual(threshold, 0.4)
        self.assertLessEqual(threshold, 0.9)

    def test_metrics_include_false_positive_counts(self) -> None:
        result = metrics(
            np.asarray([0, 0, 1, 1]),
            np.asarray([0.7, 0.2, 0.8, 0.3]),
            threshold=0.5,
        )

        self.assertEqual(
            result["confusion_matrix"]["rows_true_columns_predicted"],
            [[1, 1], [1, 1]],
        )
        self.assertEqual(result["false_positive_rate"], 0.5)

    def test_calibration_and_threshold_groups_do_not_overlap(self) -> None:
        rows = [
            {"group_id": f"group-{index}", "label": index % 2}
            for index in range(10)
        ]
        calibration, threshold = split_calibration_groups(rows, seed=7)

        self.assertEqual(set(calibration) & set(threshold), set())
        self.assertEqual(set(calibration) | set(threshold), set(range(len(rows))))
        self.assertEqual(
            {rows[index]["group_id"] for index in calibration}
            & {rows[index]["group_id"] for index in threshold},
            set(),
        )

    def test_platt_calibrator_returns_bounded_probabilities(self) -> None:
        calibrated, coefficient, intercept = fit_probability_calibrator(
            np.asarray([0, 0, 1, 1]),
            np.asarray([0.1, 0.3, 0.6, 0.9]),
        )

        self.assertGreater(coefficient, 0)
        self.assertTrue(np.all((calibrated >= 0) & (calibrated <= 1)))
        self.assertTrue(np.isfinite(intercept))


if __name__ == "__main__":
    unittest.main()
