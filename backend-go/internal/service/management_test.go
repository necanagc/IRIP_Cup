package service

import (
	"backend-go/internal/domain"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestWithPercents(t *testing.T) {
	m := withPercents(domain.MetricsSummary{
		TotalStudents:    3,
		SubmittedCount:   2,
		GostPassedCount:  1,
		AverageAiPercent: ptr(0.123456), // доля из БД
	})
	if *m.SubmittedPercent != 66.67 || *m.GostPassedPercent != 50 || *m.AverageAiPercent != 12.35 {
		t.Fatalf("unexpected percents: %v %v %v", *m.SubmittedPercent, *m.GostPassedPercent, *m.AverageAiPercent)
	}

	empty := withPercents(domain.MetricsSummary{})
	if empty.SubmittedPercent != nil || empty.GostPassedPercent != nil || empty.AverageAiPercent != nil {
		t.Fatal("empty sample must give nil percents («Нет данных»)")
	}
}
