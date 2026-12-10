package repository

import (
	"backend-go/internal/domain"
	"context"
	"fmt"
)

// UpsertGostProfile создаёт профиль или обновляет имя, кафедру и YAML-правила существующего (по коду).
func (r *DbRepository) UpsertGostProfile(ctx context.Context, profile domain.GostProfile) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO gost_profiles (code, name, department, yaml_rules)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (code) DO UPDATE
		SET name       = EXCLUDED.name,
		    department = EXCLUDED.department,
		    yaml_rules = EXCLUDED.yaml_rules`,
		profile.Code, profile.Name, profile.Department, profile.YAMLRules)
	if err != nil {
		return fmt.Errorf("upsert gost profile: %w", err)
	}
	return nil
}

// GetCurrentTopic возвращает единственный учебный топик MVP вместе с профилем ГОСТ.
func (r *DbRepository) GetCurrentTopic(ctx context.Context) (domain.Topic, error) {
	var t domain.Topic
	p := &t.GostProfile
	err := r.db.QueryRow(ctx, `
		SELECT t.id, t.title, t.gost_profile_id, t.deadline_at, t.created_at,
		       p.id, p.code, p.name, p.department, p.yaml_rules, p.updated_at
		FROM topics t
		JOIN gost_profiles p ON p.id = t.gost_profile_id
		WHERE t.id = $1`, domain.DefaultTopicID,
	).Scan(&t.ID, &t.Title, &t.GostProfileID, &t.DeadlineAt, &t.CreatedAt,
		&p.ID, &p.Code, &p.Name, &p.Department, &p.YAMLRules, &p.UpdatedAt)
	if err != nil {
		return domain.Topic{}, fmt.Errorf("get current topic: %w", notFound(err))
	}
	return t, nil
}
