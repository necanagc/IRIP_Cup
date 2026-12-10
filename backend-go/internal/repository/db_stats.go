package repository

import (
	"backend-go/internal/domain"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GetAdminDashboardStats возвращает счётчики по всем студентам (Overall) и по группам
// (group_name ASC). Проценты считает сервис; здесь AverageAiPercent — средняя вероятность
// ИИ в долях (0..1) по проверкам со статусом done, nil при пустой выборке.
func (r *DbRepository) GetAdminDashboardStats(ctx context.Context, topicID uuid.UUID) (domain.AdminDashboardStats, error) {
	var stats domain.AdminDashboardStats
	err := r.db.QueryRow(ctx, `SELECT id, title, deadline_at FROM topics WHERE id = $1`, topicID).
		Scan(&stats.TopicID, &stats.TopicTitle, &stats.DeadlineAt)
	if err != nil {
		return domain.AdminDashboardStats{}, fmt.Errorf("get admin stats: %w", notFound(err))
	}

	// Пустой набор группировки () даёт итоговую строку даже при отсутствии студентов.
	rows, err := r.db.Query(ctx, `
		SELECT GROUPING(u.group_name) = 1 AS is_total,
		       coalesce(u.group_name, ''),
		       count(u.id),
		       count(s.id),
		       count(s.id) FILTER (WHERE s.status = 'evaluated'),
		       count(r.id) FILTER (WHERE r.gost_status = 'passed'),
		       count(r.id) FILTER (WHERE r.ml_status = 'done'),
		       avg(r.ai_probability_score) FILTER (WHERE r.ml_status = 'done')
		FROM users u
		LEFT JOIN submissions s   ON s.student_id = u.id AND s.topic_id = $1
		LEFT JOIN check_reports r ON r.submission_id = s.id
		WHERE u.role = 'student'
		GROUP BY GROUPING SETS ((u.group_name), ())
		ORDER BY is_total DESC, u.group_name`, topicID)
	if err != nil {
		return domain.AdminDashboardStats{}, fmt.Errorf("get admin stats: %w", err)
	}

	stats.Groups = []domain.GroupStats{}
	var (
		isTotal bool
		group   domain.GroupStats
	)
	m := &group.Metrics
	_, err = pgx.ForEachRow(rows,
		[]any{&isTotal, &group.GroupName, &m.TotalStudents, &m.SubmittedCount, &m.EvaluatedCount,
			&m.GostPassedCount, &m.AiCheckedCount, &m.AverageAiPercent},
		func() error {
			if isTotal {
				stats.Overall = group.Metrics
			} else {
				stats.Groups = append(stats.Groups, group)
			}
			return nil
		})
	if err != nil {
		return domain.AdminDashboardStats{}, fmt.Errorf("get admin stats: %w", err)
	}
	return stats, nil
}
