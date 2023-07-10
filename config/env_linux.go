//go:build linux
// +build linux

// Copyright (c) Huawei Technologies Co., Ltd. 2022-2022. All rights reserved.

// 认证文件定义
package config

const (
	SccConfigPath     = "/home/auxproxy/security/scc.conf"
	HttpsCertFilePath = "/home/auxproxy/security/tls.crt"
	HttpsKeyFilePath  = "/home/auxproxy/security/tls.key"

	ClientHmacConfFilePath = "/home/auxproxy/security/client_hmac_conf.json"
	ServerHmacConfFilePath = "/home/auxproxy/security/server_hmac_conf.json"

	// 应用包配置
	BuildPathPrefix    = "/usr/local/app"
	DownloadPathPrefix = "/usr/local/download"
	RunLoggerPath      = "/home/auxproxy/log/run.log"
)
