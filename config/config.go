package config

type Options struct {
	CloudPlatformAddr string // 云平台访问地址，用于获取user-data等数据
	AuxProxyAddr      string
	GrpcAddr          string
	GatewayAddr       string
	CmdFleetId        string
	ScalingGroupId    string
}

var Opts Options