package worker

import (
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
	defaultMaxTextBytes   = 2 * 1024 * 1024 // Лимит текста для gRPC ML-сервиса (2 МБ)
	defaultCleanupTimeout = 2 * time.Second // Таймаут на удаление временного ключа текста черновика
)

// TextExtractor извлекает обычный UTF-8 текст из содержимого .docx-файла.
// Позволяет изолировать пакет worker от конкретной реализации internal/docx.
type TextExtractor func(data []byte) (string, error)

// Config объединяет параметры работы воркер-пула и его таймауты.
type Config struct {
	// Количество параллельных горутин-воркеров в пуле
	Concurrency int
	// Таймаут блокирующего ожидания задачи из Redis
	DequeueTimeout time.Duration
	// Начальная пауза перед повтором при ошибке Redis
	InitialBackoff time.Duration
	// Максимальная пауза экспоненциального backoff при сбоях Redis
	MaxBackoff time.Duration
	// Максимальное число попыток вызова ML-сервиса при транзиентных сбоях
	MLMaxAttempts int
	// Базовая пауза между повторными попытками вызова ML-сервиса
	MLRetryBackoff time.Duration
	// Максимальный размер текста (в байтах UTF-8), передаваемый в ML-сервис
	MaxTextBytes int
	// Таймаут на удаление временного ключа текста черновика в Redis
	CleanupTimeout time.Duration
	// Функция извлечения текста из .docx (по умолчанию заглушка до подключения internal/docx)
	ExtractText TextExtractor
}

// defaultConfig возвращает конфигурацию воркера со значениями по умолчанию.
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

// Option задаёт необязательные параметры конфигурации Worker.
type Option func(*Worker)

// WithDequeueTimeout задаёт таймаут блокирующего ожидания задачи при чтении очереди Redis.
func WithDequeueTimeout(d time.Duration) Option {
	return func(w *Worker) {
		if d > 0 {
			w.cfg.DequeueTimeout = d
		}
	}
}

// WithErrorBackoff задаёт начальную и максимальную паузу экспоненциального backoff при сбоях Redis.
func WithErrorBackoff(initial, max time.Duration) Option {
	return func(w *Worker) {
		if initial > 0 {
			w.cfg.InitialBackoff = initial
		}
		if max >= initial && max > 0 {
			w.cfg.MaxBackoff = max
		}
	}
}

// WithTextExtractor подменяет функцию извлечения текста из .docx (для подключения internal/docx или тестов).
func WithTextExtractor(fn TextExtractor) Option {
	return func(w *Worker) {
		if fn != nil {
			w.cfg.ExtractText = fn
		}
	}
}

// WithMLRetry задаёт максимальное число попыток и базовую паузу при транзиентных сбоях ML-сервиса.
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

// defaultTextExtractor используется как заглушка, пока не подключена реализация из internal/docx.
func defaultTextExtractor(_ []byte) (string, error) {
	return "", errors.New("docx text extractor is not configured")
}
