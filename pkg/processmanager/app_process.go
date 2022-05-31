// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package processmanager

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	app_process "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/configmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
)

func registerProcess(pid int, bizPid int, launchPath string, parameters string) (*apis.RegisterAppProcessResponse, error) {
	cfg := configmanager.ConfMgr.Config.InstanceConfig
	// 1. register and update app process to gateway
	registerReq := &apis.RegisterAppProcessRequest{
		PID:            pid,
		BizPID:         bizPid,
		InstanceID:     configmanager.ConfMgr.Config.InstanceID,
		ScalingGroupID: configmanager.ConfMgr.Config.ScalingGroupID,
		FleetID:        configmanager.ConfMgr.Config.FleetID,
		PublicIP:       configmanager.ConfMgr.Config.PublicIP,
		PrivateIP:      configmanager.ConfMgr.Config.PrivateIP,
		AuxProxyPort:   configmanager.ConfMgr.AuxProxyPort,

		MaxServerSessionNum:                     cfg.RuntimeConfiguration.MaxConcurrentServerSessionsPerProcess,
		NewServerSessionProtectionPolicy:        cfg.ServerSessionProtectionPolicy,
		ServerSessionProtectionTimeLimitMinutes: cfg.ServerSessionProtectionTimeLimitMinutes,
		ServerSessionActivationTimeoutSeconds:   cfg.RuntimeConfiguration.ServerSessionActivationTimeoutSeconds,
		LaunchPath:                              launchPath,
		Parameters:                              parameters,
	}

	return clients.GWClient.RegisterProcess(registerReq)
}

func updateProcess(clientPort, grpcPort int, logPath []string, id string) (*apis.UpdateAppProcessResponse, error) {
	updateReq := &apis.UpdateAppProcessRequest{
		ClientPort: clientPort,
		GrpcPort:   grpcPort,
		LogPath:    logPath,
		State:      app_process.AppProcessStateActive,
	}

	return clients.GWClient.UpdateProcess(id, updateReq)
}
