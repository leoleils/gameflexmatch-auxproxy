// +build windows

package config

const (
	SccConfigPath     = "C:/Program Files/auxproxy/security/scc.conf"
	HttpsCertFilePath = "C:/Program Files/auxproxy/security/tls.crt"
	HttpsKeyFilePath  = "C:/Program Files/auxproxy/security/tls.key"

	// hmac配置
	ClientHmacConfFilePath = "C:/Program Files/auxproxy/security/client_hmac_conf.json"
	ServerHmacConfFilePath = "C:/Program Files/auxproxy/security/server_hmac_conf.json"
)
