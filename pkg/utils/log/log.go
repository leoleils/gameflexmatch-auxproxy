// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package log

import (
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/config"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"go.uber.org/zap"
)

var (
	Logger      *zap.Logger
	SugarLogger *zap.SugaredLogger
)

func newWinFileSink(u *url.URL) (zap.Sink, error) {
	// Remove leading slash left by url.Parse()
	var name string
	if u.Path != "" {
		name = u.Path[1:]
	} else if u.Opaque != "" {
		name = u.Opaque[1:]
	} else {
		return nil, fmt.Errorf("path error")
	}
	return os.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0644)
}

func init() {
	// 创建目录
	err := os.MkdirAll(config.OutputPathDir, os.ModePerm)
	if err != nil {
		return
	}

	var logFilePath string
	tmpPath := path.Join(config.OutputPathDir, fmt.Sprintf("%s.log", getLogName()))
	if runtime.GOOS == "windows" {
		logFilePath = filepath.Join("winfile:///", tmpPath)
		err := zap.RegisterSink("winfile", newWinFileSink)
		if err != nil {
			fmt.Printf("[logger] failed to register sink zap for %v\n", err)
			return
		}
	} else {
		logFilePath = tmpPath
	}

	cfg := zap.NewProductionConfig()
	cfg.OutputPaths = []string{
		logFilePath,
		"stdout",
	}
	logger, err := cfg.Build()
	if err != nil {
		fmt.Printf("[logger] failed to new zap log for %v\n", err)
		return
	}

	Logger = logger
	SugarLogger = logger.Sugar()
}

func getLogName() string {
	str := time.Now().Format("2006-01-02 15:04:05")
	strs := strings.Split(str, " ")
	rsl := strs[0]
	str1s := strings.Split(strs[1], ":")
	for i := 0; i < len(str1s); i++ {
		rsl += fmt.Sprintf("-%s", str1s[i])
	}
	return rsl
}
