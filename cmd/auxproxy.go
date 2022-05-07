// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package main

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/httpserver"
	"flag"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/configmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/grpcserver"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/healthchecker"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/processmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
)

type Options struct {
	auxProxyAddr   string
	grpcAddr       string
	gatewayAddr    string
	cmdFleetId     string
	scalingGroupId string
}

var opts Options

func init() {
	flag.StringVar(&opts.auxProxyAddr, "auxproxy-address", "0.0.0.0:60001", "auxproxy address")
	flag.StringVar(&opts.grpcAddr, "grpc-address", "0.0.0.0:60002",
		"grpc address, this should listen at localhost, or we can not get right peer ip")
	flag.StringVar(&opts.gatewayAddr, "gateway-address", "", "application gateway address")
	flag.StringVar(&opts.gatewayAddr, "gateway-address", "", "application gateway address")
	flag.StringVar(&opts.cmdFleetId, "cmd-fleet-id", "", "fleet id from cmd")
	flag.StringVar(&opts.scalingGroupId, "scaling-group-id", "", "scaling group id from cmd")

}

func main() {
	flag.Parse()

	// 1. init process manager
	processmanager.InitProcessManager(60 * time.Second) // default process check interval

	// 2. init config manager
	_, p, err := net.SplitHostPort(opts.auxProxyAddr)
	if err != nil {
		log.SugarLogger.Errorf("[main] invalid auxproxy addr %s", opts.auxProxyAddr)
		return
	}
	log.SugarLogger.Infof("auxproxyaddr %s, port %s", opts.auxProxyAddr, p)
	err = configmanager.InitConfigManager(opts.gatewayAddr, p, opts.cmdFleetId, opts.scalingGroupId, 60*time.Second) // default config fetch interval
	if err != nil {
		log.SugarLogger.Errorf("[main] failed to init config manager for %v", err)
		return
	}

	// 3. init gateway client
	clients.InitGatewayClient(configmanager.ConfMgr.GatewayAddr)

	// 4. let config manager to get runtime config
	configmanager.ConfMgr.Work()

	// wait for config manager to get config
	<-configmanager.ConfMgr.ConfigGetChan

	// 5. init and start grpc server
	grpcserver.InitGrpcServer(configmanager.ConfMgr.Config.FleetID, configmanager.ConfMgr.Config.InstanceID,
		opts.grpcAddr)
	grpcserver.GServer.Work()

	httpserver.InitHttpServer(opts.auxProxyAddr)
	httpserver.Server.Work()

	// 6. init and start health checker
	healthchecker.InitHealthChecker(30 * time.Second) // default health check interval
	healthchecker.HChecker.Work()

	// 5. let process manager to start process
	processmanager.ProcessMgr.Work()

	c := make(chan os.Signal)
	signal.Notify(c, syscall.SIGINT, syscall.SIGTERM)
	<-c
}
