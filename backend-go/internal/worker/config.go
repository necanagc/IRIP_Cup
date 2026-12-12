package worker

import (
	"backend-go/internal/domain"
	"errors"
	"time"
)

const (
	defaultConcurrency    = 1
	defaultDequeueTimeout = 2 * time.Second
	defaultInitialBackoff = 200 * time.Millisecond
	defaultMaxBackoff     = 5 * time.Second
	defaultMLMaxAttempts  = 3
	defaultMLRetryBackoff = 500 * time.Millisecond
	defaultMaxTextBytes   = 2 * 1024 * 1024 // лимит gRPC ML-сервиса
	defaultCleanupTimeout = 2 * time.Second // на финализацию задачи при shutdown
)

type TextExtractor func(data []byte) (string, error)

type Config struct {
	Concurrency    int
	DequeueTimeout time.Duration
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
	MLMaxAttempts  int
	MLRetryBackoff time.Duration
	MaxTextBytes   int
	CleanupTimeout      time.Duration
	ExtractText         TextExtractor
	DomainTextExtractor domain.TextExtractor
}

func defaultConfig(concurrency int) Config {
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}
	return Config{
		Concurrency:    concurrency,
		DequeueTimeout: defaultDequeueTimeout,
		InitialBackoff: defaultInitialBackoff,
		MaxBackoff:     defaultMaxBackoff,
		MLMaxAttempts:  defaultMLMaxAttempts,
		MLRetryBackoff: defaultMLRetryBackoff,
		MaxTextBytes:   defaultMaxTextBytes,
		CleanupTimeout: defaultCleanupTimeout,
		ExtractText:    defaultTextExtractor,
	}
}

type Option func(*Worker)

func WithDequeueTimeout(d time.Duration) Option {
	return func(w *Worker) {
		if d > 0 {
			w.cfg.DequeueTimeout = d
		}
	}
}

func WithErrorBackoff(initial, max time.Duration) Option {
	return func(w *Worker) {
		if initial > 0 {
			w.cfg.InitialBackoff = initial
		}
		if max > 0 {
			w.cfg.MaxBackoff = max
		}
		if w.cfg.MaxBackoff < w.cfg.InitialBackoff {
			w.cfg.MaxBackoff = w.cfg.InitialBackoff
		}
	}
}

func WithTextExtractor(fn TextExtractor) Option {
	return func(w *Worker) {
		if fn != nil {
			w.cfg.ExtractText = fn
		}
	}
}

func WithDomainTextExtractor(ext domain.TextExtractor) Option {
	return func(w *Worker) {
		if ext != nil {
			w.cfg.DomainTextExtractor = ext
		}
	}
}

func WithMLRetry(maxAttempts int, baseBackoff time.Duration) Option {
	return func(w *Worker) {
		if maxAttempts > 0 {
			w.cfg.MLMaxAttempts = maxAttempts
		}
		if baseBackoff >= 0 {
			w.cfg.MLRetryBackoff = baseBackoff
		}
	}
}

func defaultTextExtractor(_ []byte) (string, error) {
	return "", errors.New("docx text extractor is not configured")
}
