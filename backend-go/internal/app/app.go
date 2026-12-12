package app

import (
	"backend-go/internal/config"
	"backend-go/internal/docx"
	"backend-go/internal/domain"
	mlpb "backend-go/internal/gen/proto/ml"
	"backend-go/internal/gost"
	"backend-go/internal/repository"
	"backend-go/internal/repository/storage"
	"backend-go/internal/security"
	"backend-go/internal/service"
	mlgrpc "backend-go/internal/transport/grpc"
	httpapi "backend-go/internal/transport/http"
	"backend-go/internal/transport/http/handlers"
	"backend-go/internal/worker"
	logs "backend-go/pkg/logger"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"syscall"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Run(ctx context.Context) error {
	cfg, err := config.NewConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger, err := logs.NewLogger(logs.LoggerParams{
		Level:  cfg.Logger.Level,
		Status: cfg.Logger.Status,
	})
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer func() {
		if syncErr := logger.Sync(); syncErr != nil && !errors.Is(syncErr, syscall.EINVAL) && !errors.Is(syncErr, syscall.ENOTTY) && !errors.Is(syncErr, os.ErrInvalid) {
			_, _ = fmt.Fprintf(os.Stderr, "logger sync failed: %v\n", syncErr)
		}
	}()

	if err := os.MkdirAll(cfg.Storage.LocalDir, 0o755); err != nil {
		return fmt.Errorf("create storage dir: %w", err)
	}

	pgCtx, pgCancel := context.WithTimeout(ctx, cfg.Postgres.ConnectTimeout)
	postgres, err := storage.NewPool(pgCtx, storage.PostgresParams{
		Host:              cfg.Postgres.Host,
		Port:              cfg.Postgres.Port,
		DB:                cfg.Postgres.DB,
		User:              cfg.Postgres.User,
		Password:          cfg.Postgres.Password,
		SSLMode:           cfg.Postgres.SSLMode,
		MaxConns:          cfg.Postgres.MaxConns,
		MinConns:          cfg.Postgres.MinConns,
		MaxConnLifetime:   cfg.Postgres.MaxConnLifetime,
		MaxConnIdleTime:   cfg.Postgres.MaxConnIdleTime,
		HealthCheckPeriod: cfg.Postgres.HealthCheckPeriod,
		ConnectTimeout:    cfg.Postgres.ConnectTimeout,
		StatementTimeout:  cfg.Postgres.StatementTimeout,
	})
	pgCancel()
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer func() {
		logger.Info("closing postgres pool")
		postgres.Close()
	}()

	rdb := storage.NewRedis(ctx, storage.RedisParams{
		Host:            cfg.Redis.Host,
		Port:            cfg.Redis.Port,
		DB:              cfg.Redis.DB,
		User:            cfg.Redis.User,
		Password:        cfg.Redis.Password,
		PoolSize:        cfg.Redis.PoolSize,
		MinIdleConns:    cfg.Redis.MinIdleConns,
		PoolTimeout:     cfg.Redis.PoolTimeout,
		ConnMaxIdleTime: cfg.Redis.ConnMaxIdleTime,
		DialTimeout:     cfg.Redis.DialTimeout,
		ReadTimeout:     cfg.Redis.ReadTimeout,
		WriteTimeout:    cfg.Redis.WriteTimeout,
		MaxRetries:      cfg.Redis.MaxRetries,
	}, logger)
	defer func() {
		logger.Info("closing redis client")
		if err := rdb.Close(); err != nil {
			logger.Error("close redis failed", zap.Error(err))
		}
	}()

	mlConn, err := grpc.NewClient(
		cfg.ML.ServiceGRPCAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("init ml grpc client: %w", err)
	}
	defer func() {
		logger.Info("closing ml grpc connection")
		if err := mlConn.Close(); err != nil {
			logger.Error("close ml grpc connection failed", zap.Error(err))
		}
	}()

	privateKeyPEM, err := os.ReadFile(cfg.JWT.PrivateKeyPath)
	if err != nil {
		return fmt.Errorf("read jwt private key: %w", err)
	}
	publicKeyPEM, err := os.ReadFile(cfg.JWT.PublicKeyPath)
	if err != nil {
		return fmt.Errorf("read jwt public key: %w", err)
	}

	tokenMgr, err := security.NewTokenManager(security.JWTParams{
		PrivateKeyPEM:   privateKeyPEM,
		PublicKeyPEM:    publicKeyPEM,
		AccessTokenTTL:  cfg.JWT.AccessTokenTTL,
		RefreshTokenTTL: cfg.JWT.RefreshTokenTTL,
	})
	if err != nil {
		return fmt.Errorf("init token manager: %w", err)
	}

	dbRepo := repository.NewDbRepository(postgres, logger)
	fileRepo := repository.NewFileRepository(cfg.Storage.LocalDir, logger)
	redisRepo := repository.NewRedisRepository(rdb, cfg.Redis.AIQueueKey, logger)

	hasher := security.NewArgonHasher(
		cfg.Argon.Memory,
		cfg.Argon.Iterations,
		cfg.Argon.Parallelism,
		cfg.Argon.SaltLength,
		cfg.Argon.KeyLength,
	)

	mlClient := mlgrpc.NewMLClient(mlpb.NewMLServiceClient(mlConn), cfg.ML.GRPCTimeout, logger)

	authSvc := service.NewAuthService(dbRepo, hasher, tokenMgr, cfg.JWT.RefreshTokenTTL, logger)
	const mb = 1 << 20
	uploadLimits := domain.UploadLimits{
		MaxFileBytes: int64(cfg.Docx.MaxUploadMB) * mb,
		MaxXMLBytes:  int64(cfg.Docx.MaxXMLMB) * mb,
		MaxZipFiles:  cfg.Docx.MaxZipFiles,
	}

	gostProfiles, parsedProfiles, err := gost.LoadProfilesFromDir(cfg.Docx.GostProfilesDir)
	if err != nil {
		return fmt.Errorf("load gost profiles: %w", err)
	}
	for _, gp := range gostProfiles {
		upsertCtx, upsertCancel := context.WithTimeout(ctx, cfg.Postgres.StatementTimeout)
		err := dbRepo.UpsertGostProfile(upsertCtx, gp)
		upsertCancel()
		if err != nil {
			return fmt.Errorf("sync gost profile %s: %w", gp.Code, err)
		}
	}
	logger.Info("synced gost profiles", zap.Int("count", len(gostProfiles)))

	docxParser := docx.NewParser(uploadLimits)
	textExtractor := docx.NewExtractor(uploadLimits)
	gostChecker := gost.NewChecker(docxParser, gost.WithPreloadedProfiles(parsedProfiles))

	submissionSvc := service.NewSubmissionService(service.SubmissionDeps{
		DB:       dbRepo,
		Files:    fileRepo,
		Redis:    redisRepo,
		Gost:     gostChecker,
		Text:     textExtractor,
		Limits:   uploadLimits,
		DraftTTL: cfg.Redis.EphemeralCheckTTL,
		Logger:   logger,
	})
	managementSvc := service.NewManagementService(dbRepo, logger)

	aiWorker := worker.NewWorker(
		dbRepo,
		fileRepo,
		redisRepo,
		mlClient,
		cfg.ML.WorkerConcurrency,
		logger,
		worker.WithDomainTextExtractor(textExtractor),
	)

	handler := handlers.NewHandler(handlers.HandlerParams{
		Auth:        authSvc,
		Submissions: submissionSvc,
		Management:  managementSvc,
		Cookie: handlers.CookieSettings{
			Name:     cfg.Cookie.Name,
			Path:     cfg.Cookie.Path,
			Domain:   cfg.Cookie.Domain,
			Secure:   cfg.Cookie.Secure,
			HTTPOnly: cfg.Cookie.HTTPOnly,
			SameSite: cfg.Cookie.SameSite,
		},
		MaxUploadBytes: uploadLimits.MaxFileBytes,
		Logger:         logger,
	})
	router, err := httpapi.NewRouter(httpapi.RouterParams{
		Handler:        handler,
		Logger:         logger,
		PublicKey:      tokenMgr.PublicKey(),
		AllowedOrigins: cfg.CORS.AllowedOrigins,
	})
	if err != nil {
		return fmt.Errorf("init http router: %w", err)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.HTTPServer.Port,
		Handler:           router,
		ReadTimeout:       cfg.HTTPServer.ReadTimeout,
		ReadHeaderTimeout: cfg.HTTPServer.ReadHeaderTimeout,
		WriteTimeout:      cfg.HTTPServer.WriteTimeout,
		IdleTimeout:       cfg.HTTPServer.IdleTimeout,
	}

	workerCtx, workerCancel := context.WithCancel(context.Background())
	var workerWG sync.WaitGroup
	workerWG.Add(1)
	go func() {
		defer workerWG.Done()
		if err := aiWorker.Run(workerCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("ai worker stopped with error", zap.Error(err))
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting http server", zap.String("port", cfg.HTTPServer.Port))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http server failed: %w", err)
		}
	}()

	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("shutting down http server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTPServer.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			runErr = fmt.Errorf("shutdown http server: %w", err)
		}
	case err := <-errCh:
		runErr = err
	}

	workerCancel()
	workerWG.Wait()

	return runErr
}
