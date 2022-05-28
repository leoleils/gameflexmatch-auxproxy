module codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy

go 1.16

require (
	codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway v0.0.0-00010101000000-000000000000
	github.com/beego/beego/v2 v2.0.2
	github.com/mitchellh/go-ps v1.0.0
	go.uber.org/zap v1.21.0
	google.golang.org/grpc v1.43.0
	google.golang.org/protobuf v1.26.0
)

replace codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway => ../AppGateway/
