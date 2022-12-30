//go:build linux
// +build linux

package config

const (
	SccConfigPath     = "/etc/auxproxy/security/scc.conf"
	HttpsCertFilePath = "/etc/auxproxy/security/tls.crt"
	HttpsKeyFilePath  = "/etc/auxproxy/security/tls.key"

	ClientHmacConfFilePath = "/etc/auxproxy/security/client_hmac_conf.json"
	ServerHmacConfFilePath = "/etc/auxproxy/security/server_hmac_conf.json"

	// 应用包配置
	BuildPathPrefix    = "/local/app"
	DownloadPathPrefix = "/local/download"
	RunLoggerPath      = "/etc/auxproxy/log/run.log"
)
