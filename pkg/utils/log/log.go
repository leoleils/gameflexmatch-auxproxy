// Copyright (c) Huawei Technologies Co., Ltd. 2022-2022. All rights reserved.

// 日志模块
package log

import (
	"fmt"

	"go.uber.org/zap"
)

var (
	Logger      *zap.Logger
	SugarLogger *zap.SugaredLogger
)

func init() {
	logger, err := zap.NewProduction()
	if err != nil {
		fmt.Printf("[logger] failed to new zap log for %v\n", err)
	}

	Logger = logger
	SugarLogger = logger.Sugar()
}
