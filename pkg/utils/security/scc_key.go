// Copyright (c) Huawei Technologies Co., Ltd. 2022-2022. All rights reserved.

// 安全模块初始化
package security

import (
	"cryptoapi"

	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/config"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/utils/log"
)

// InitSccKey init scc key
func InitSccKey() error {
	log.RunLogger.Infof("start to init scc key")
	if err := cryptoapi.Initialize(config.SccConfigPath); err != nil {
		log.RunLogger.Errorf("init scc key err for %v", err)
		return err
	}

	log.RunLogger.Infof("finish init scc key")
	return nil
}

// UnInitSccKey uninitialize scc key
func UnInitSccKey() error {
	return cryptoapi.Finalize()
}
