package logger

import (
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"

	"example.com/base/internal/common/config"
)

// New 同时支持控制台与按大小滚动的文件日志。
func New(c config.Log) (*zap.Logger, func(), error) {
	level := zapcore.InfoLevel
	if err := level.UnmarshalText([]byte(c.Level)); err != nil {
		return nil, nil, err
	}
	sinks := []zapcore.WriteSyncer{zapcore.AddSync(os.Stdout)}
	var file *lumberjack.Logger
	if c.File != "" {
		file = &lumberjack.Logger{Filename: c.File, MaxSize: 100, MaxBackups: 5, MaxAge: 30, Compress: true}
		sinks = append(sinks, zapcore.AddSync(file))
	}
	enc := zap.NewProductionEncoderConfig()
	enc.EncodeTime = zapcore.ISO8601TimeEncoder
	log := zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(enc), zapcore.NewMultiWriteSyncer(sinks...), level), zap.AddCaller())
	return log, func() {
		_ = log.Sync()
		if file != nil {
			_ = file.Close()
		}
	}, nil
}
