package logger

import (
	"fmt"
	"os"
	"strings"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type LoggerParams struct {
	Level  string
	Status string
}

func NewLogger(loggerParams LoggerParams) (*zap.Logger, error) {
	logLevel, err := zapcore.ParseLevel(strings.TrimSpace(loggerParams.Level))
	if err != nil {
		return nil, err
	}

	status := strings.ToLower(strings.TrimSpace(loggerParams.Status))

	var encoder zapcore.Encoder
	switch status {
	case "production":
		encoderConfig := zapcore.EncoderConfig{
			MessageKey:     "msg",
			LevelKey:       "level",
			TimeKey:        "timestamp",
			NameKey:        "logger",
			CallerKey:      "caller",
			FunctionKey:    zapcore.OmitKey,
			StacktraceKey:  "stacktrace",
			LineEnding:     zapcore.DefaultLineEnding,
			EncodeLevel:    zapcore.LowercaseLevelEncoder,
			EncodeTime:     zapcore.ISO8601TimeEncoder,
			EncodeDuration: zapcore.MillisDurationEncoder,
			EncodeCaller:   zapcore.ShortCallerEncoder,
			EncodeName:     zapcore.FullNameEncoder,
		}
		encoder = zapcore.NewJSONEncoder(encoderConfig)

	case "development":
		encoderConfig := zapcore.EncoderConfig{
			MessageKey:       "msg",
			LevelKey:         "level",
			TimeKey:          "time",
			NameKey:          "logger",
			CallerKey:        "caller",
			FunctionKey:      zapcore.OmitKey,
			StacktraceKey:    "stacktrace",
			LineEnding:       zapcore.DefaultLineEnding,
			EncodeLevel:      zapcore.CapitalColorLevelEncoder,
			EncodeTime:       zapcore.ISO8601TimeEncoder,
			EncodeDuration:   zapcore.StringDurationEncoder,
			EncodeCaller:     zapcore.FullCallerEncoder,
			EncodeName:       zapcore.FullNameEncoder,
			ConsoleSeparator: "\t",
		}
		encoder = zapcore.NewConsoleEncoder(encoderConfig)

	default:
		return nil, fmt.Errorf("invalid LOGGER_STATUS=%q: use production or development", loggerParams.Status)
	}

	core := zapcore.NewCore(encoder, zapcore.Lock(os.Stdout), logLevel)

	options := []zap.Option{
		zap.AddCaller(),
		zap.AddStacktrace(zapcore.ErrorLevel),
	}
	if status == "development" {
		options = append(options, zap.Development())
	}

	return zap.New(core, options...), nil
}
