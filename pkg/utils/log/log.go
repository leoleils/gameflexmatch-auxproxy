// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package log

import (
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/config"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"os"
)

var (
	Logger      *zap.Logger
	SugarLogger *zap.SugaredLogger
)

func init() {
	err := os.MkdirAll(config.LogPath, os.ModePerm)
	if err != nil {
		return
	}
	file, err := os.Create(config.LogPath + "/auxproxy_run.log")
	if err != nil {
		return
	}

	writeSyncer := zapcore.AddSync(file)
	encoder := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	core := zapcore.NewCore(encoder, writeSyncer, zapcore.DebugLevel)

	logger := zap.New(core)

	Logger = logger
	SugarLogger = logger.Sugar()
}
