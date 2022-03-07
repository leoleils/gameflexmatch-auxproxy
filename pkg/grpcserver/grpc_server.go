package grpcserver

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	app_process "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/app-process"
	server_session "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/server-session"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/configmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
	"context"
	"fmt"
	"net"
	"sync"

	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/healthchecker"
	grpc_helper "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/grpc-helper"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
	auxproxyservice "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/sdk/auxproxy_service"
	"google.golang.org/grpc"
)

type GrpcServer struct {
	FleetID    string
	InstanceID string
	Addr       string
	auxproxyservice.GseGrpcSdkServiceServer
}

var GServer *GrpcServer

func InitGrpcServer(fleetID, instanceID string, addr string) {
	var once sync.Once

	once.Do(func() {
		GServer = &GrpcServer{
			FleetID:    fleetID,
			InstanceID: instanceID,
			Addr:       addr,
		}
	})
}

func (g *GrpcServer) Work() {
	lis, err := net.Listen("tcp", g.Addr)
	if err != nil {
		log.SugarLogger.Errorf("[status center] failed to listen: %v", err)
		return
	}

	gs := grpc.NewServer()
	auxproxyservice.RegisterGseGrpcSdkServiceServer(gs, g)
	go gs.Serve(lis)

	log.SugarLogger.Infof("[grpc server] succeed to start grpc server")
}

func (g *GrpcServer) ProcessReady(ctx context.Context, req *auxproxyservice.ProcessReadyRequest) (*auxproxyservice.AuxProxyResponse, error) {
	// Use process aux proxy service client's ip and port to uniquely mark a process
	ip, port, err := grpc_helper.GetIPPortFromGrpc(ctx)
	if err != nil {
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to get ip and port from request")
	}

	log.SugarLogger.Infof("[sdk server] succeed to get a process ready signal from %s:%s with pid %d grpc port %d, client port %d\n", ip, port, req.Pid, req.GrpcPort, req.ClientPort)

	pid := int(req.Pid)

	// 1. register app process to gateway
	r := &apis.RegisterAppProcessRequest{
		PID:                                   pid,
		InstanceID:                            configmanager.ConfMgr.Config.InstanceID,
		FleetID:                               configmanager.ConfMgr.Config.FleetID,
		PublicIP:                              configmanager.ConfMgr.Config.PublicIP,
		PrivateIP:                             configmanager.ConfMgr.Config.PrivateIP,
		AuxProxyPort:                          configmanager.ConfMgr.AuxProxyPort,
		ClientPort:                            int(req.ClientPort),
		GrpcPort:                              int(req.GrpcPort),
		LogPath:                               req.LogPathsToUpload,
		MaxServerSessionNum:                   1,
		NewServerSessionProtectionPolicy:      "",
		ServerSessionActivationTimeoutSeconds: configmanager.ConfMgr.Config.RuntimeConfig.ServerSessionActivationTimeoutSeconds,
	}

	res, err := clients.GWClient.RegisterProcess(r)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to create process to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to add process to gateway")
	}

	log.SugarLogger.Infof("[sdk server] succeed to register an app process to app gateway")

	// 2. create process info in health checker
	err = healthchecker.HChecker.CreateProcess(pid, &healthchecker.Process{
		PID:        pid,
		Id:         res.AppProcess.ID,
		IP:         ip,
		ClientPort: int(req.ClientPort),
		GrpcPort:   int(req.GrpcPort),
		Status:     "",
	})
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to create process to health checker for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to add process to health checker")
	}

	return &auxproxyservice.AuxProxyResponse{}, nil
}

func (g *GrpcServer) ProcessEnding(ctx context.Context, req *auxproxyservice.ProcessEndingRequest) (*auxproxyservice.AuxProxyResponse, error) {
	// Use process aux proxy service client's ip and port to uniquely mark a process
	ip, port, err := grpc_helper.GetIPPortFromGrpc(ctx)
	if err != nil {
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to get ip and port from request")
	}

	pid := int(req.Pid)

	log.SugarLogger.Infof("[sdk server] succeed to get a process ending signal from %s:%s with pid %d", ip, port, pid)

	pro, err := healthchecker.HChecker.ReadProcess(pid)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to read a process before deleting it for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to read a process before deleting process from health checker")
	}

	// 1. set app process terminated to gateway
	r := &apis.UpdateAppProcessRequest{
		State: app_process.StateTerminated,
	}
	_, err = clients.GWClient.UpdateProcess(pro.Id, r)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to delete process to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to delete process to gateway")
	}

	log.SugarLogger.Infof("[sdk server] succeed to set an app process %s to terminated to app gateway", pro.Id)

	// 2. delete process info in health checker
	err = healthchecker.HChecker.DeleteProcess(pid)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to delete process from health checker for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to delete process from health checker")
	}

	return &auxproxyservice.AuxProxyResponse{}, nil
}

func (g *GrpcServer) ActivateGameServerSession(ctx context.Context,
	req *auxproxyservice.ActivateGameServerSessionRequest) (*auxproxyservice.AuxProxyResponse, error) {

	log.SugarLogger.Infof("[sdk server] grpc sever receive ActivateGameServerSession")
	// active server session to gateway
	r := &apis.UpdateServerSessionRequestForAuxProxy{
		State:       server_session.StateActive,
		StateReason: "process server session ready",
	}
	_, err := clients.GWClient.UpdateServerSessionState(req.GameServerSessionId, r)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to update server session to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to update server session to gateway")
	}
	log.SugarLogger.Infof("[sdk server] success update server session id %s with req %v to gateway", req.GameServerSessionId, r)
	return &auxproxyservice.AuxProxyResponse{}, nil
}

func (g *GrpcServer) TerminateGameServerSession(ctx context.Context,
	req *auxproxyservice.TerminateGameServerSessionRequest) (*auxproxyservice.AuxProxyResponse, error) {

	// termintate server session to gateway
	r := &apis.UpdateServerSessionRequestForAuxProxy{
		State:       server_session.StateTerminated,
		StateReason: "process terminate the server session",
	}
	_, err := clients.GWClient.UpdateServerSessionState(req.GameServerSessionId, r)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to update server session to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to update server session to gateway")
	}
	log.SugarLogger.Infof("[sdk server] success update server session id %s with req %v to gateway", req.GameServerSessionId, r)
	return &auxproxyservice.AuxProxyResponse{}, nil

}
