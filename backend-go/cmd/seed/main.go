package main

import (
	"backend-go/internal/config"
	"backend-go/internal/domain"
	"backend-go/internal/repository/storage"
	"backend-go/internal/security"
	"context"
	"flag"
	"fmt"
	"log"
	"os/signal"
	"syscall"
)

type seedUser struct {
	Login       string
	Password    string
	Role        domain.UserRole
	DisplayName string
	GroupName   *string
}

func ptr(s string) *string {
	return &s
}

func main() {
	pgHost := flag.String("pg-host", "", "override POSTGRES_HOST (e.g. 127.0.0.1 when running from host)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.NewConfig()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if *pgHost != "" {
		cfg.Postgres.Host = *pgHost
	}

	pgCtx, pgCancel := context.WithTimeout(ctx, cfg.Postgres.ConnectTimeout)
	defer pgCancel()

	pool, err := storage.NewPool(pgCtx, storage.PostgresParams{
		Host:              cfg.Postgres.Host,
		Port:              cfg.Postgres.Port,
		DB:                cfg.Postgres.DB,
		User:              cfg.Postgres.User,
		Password:          cfg.Postgres.Password,
		SSLMode:           cfg.Postgres.SSLMode,
		MaxConns:          cfg.Postgres.MaxConns,
		MinConns:          1,
		MaxConnLifetime:   cfg.Postgres.MaxConnLifetime,
		MaxConnIdleTime:   cfg.Postgres.MaxConnIdleTime,
		HealthCheckPeriod: cfg.Postgres.HealthCheckPeriod,
		ConnectTimeout:    cfg.Postgres.ConnectTimeout,
		StatementTimeout:  cfg.Postgres.StatementTimeout,
	})
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	hasher := security.NewArgonHasher(
		cfg.Argon.Memory,
		cfg.Argon.Iterations,
		cfg.Argon.Parallelism,
		cfg.Argon.SaltLength,
		cfg.Argon.KeyLength,
	)

	users := []seedUser{
		{
			Login:       "student",
			Password:    "student",
			Role:        domain.RoleStudent,
			DisplayName: "Иванов Иван Алексеевич",
			GroupName:   ptr("ДЕМО-01-00"),
		},
		{
			Login:       "student2",
			Password:    "student2",
			Role:        domain.RoleStudent,
			DisplayName: "Смирнова Анна Дмитриевна",
			GroupName:   ptr("ДЕМО-01-00"),
		},
		{
			Login:       "student3",
			Password:    "student3",
			Role:        domain.RoleStudent,
			DisplayName: "Козлов Дмитрий Сергеевич",
			GroupName:   ptr("ДЕМО-02-00"),
		},
		{
			Login:       "teacher",
			Password:    "teacher",
			Role:        domain.RoleTeacher,
			DisplayName: "Петров Алексей Сергеевич",
		},
		{
			Login:       "admin",
			Password:    "admin",
			Role:        domain.RoleAdmin,
			DisplayName: "Смирнова Елена Викторовна",
		},
	}

	inserted := 0
	for _, u := range users {
		hash, err := hasher.Hash(u.Password)
		if err != nil {
			log.Fatalf("hash password for %s: %v", u.Login, err)
		}
		tag, err := pool.Exec(ctx, `
			INSERT INTO users (login, password_hash, role, display_name, group_name)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (lower(login)) DO NOTHING`,
			u.Login, hash, string(u.Role), u.DisplayName, u.GroupName,
		)
		if err != nil {
			log.Fatalf("insert user %s: %v", u.Login, err)
		}
		if tag.RowsAffected() > 0 {
			inserted++
			fmt.Printf("seeded user: %s (%s)\n", u.Login, u.Role)
		} else {
			fmt.Printf("user already exists: %s\n", u.Login)
		}
	}

	fmt.Printf("seed completed: %d inserted, %d total demo users\n", inserted, len(users))
}
