package grpcserver

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	app_process "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/app-process"
	client_session "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/client-session"
	server_session "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/server-session"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/configmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
	"context"
	"fmt"
	"net"
	"strconv"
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

	// 1. register and update app process to gateway
	registerReq := &apis.RegisterAppProcessRequest{
		PID:            pid,
		InstanceID:     configmanager.ConfMgr.Config.InstanceID,
		ScalingGroupID: configmanager.ConfMgr.Config.ScalingGroupID,
		FleetID:        configmanager.ConfMgr.Config.FleetID,
		PublicIP:       configmanager.ConfMgr.Config.PublicIP,
		PrivateIP:      configmanager.ConfMgr.Config.PrivateIP,
		AuxProxyPort:   configmanager.ConfMgr.AuxProxyPort,

		MaxServerSessionNum:                     configmanager.ConfMgr.Config.InstanceConfig.RuntimeConfiguration.MaxConcurrentServerSessionsPerProcess,
		NewServerSessionProtectionPolicy:        configmanager.ConfMgr.Config.InstanceConfig.ServerSessionProtectionPolicy,
		ServerSessionProtectionTimeLimitMinutes: configmanager.ConfMgr.Config.InstanceConfig.ServerSessionProtectionTimeLimitMinutes,
		ServerSessionActivationTimeoutSeconds:   configmanager.ConfMgr.Config.InstanceConfig.RuntimeConfiguration.ServerSessionActivationTimeoutSeconds,
	}

	res, err := clients.GWClient.RegisterProcess(registerReq)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to create process to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to add process to gateway")
	}

	log.SugarLogger.Infof("[sdk server] succeed to register an app process to app gateway")

	updateReq := &apis.UpdateAppProcessRequest{
		ClientPort: int(req.ClientPort),
		GrpcPort:   int(req.GrpcPort),
		LogPath:    req.LogPathsToUpload,
		State:      app_process.StateActive,
	}

	_, err = clients.GWClient.UpdateProcess(res.AppProcess.ID, updateReq)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to update process to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to update process to gateway")
	}

	log.SugarLogger.Infof("[sdk server] succeed to update an app process to app gateway")

	// 2. create process info in health checker
	err = healthchecker.HChecker.CreateProcess(pid, &healthchecker.Process{
		PID:        pid,
		Id:         res.AppProcess.ID,
		IP:         ip,
		ClientPort: int(req.ClientPort),
		GrpcPort:   int(req.GrpcPort),
		Status:     "",
		LogPath:    req.LogPathsToUpload,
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
	r := &apis.UpdateAppProcessStateRequest{
		State: app_process.StateTerminated,
	}
	_, err = clients.GWClient.UpdateProcessState(pro.Id, r)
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

//玩家加入 改变状态,server session 中的client session count加1
func (g *GrpcServer) AcceptPlayerSession(ctx context.Context,
	req *auxproxyservice.AcceptPlayerSessionRequest) (*auxproxyservice.AuxProxyResponse, error) {
	r := &apis.UpdateClientSessionRequestForAuxProxy{
		State: client_session.StateConnected,
	}

	_, err := clients.GWClient.UpdateClientSessionState(req.PlayerSessionId, r)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to update client session to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed ti update client session to gateway")
	}
	log.SugarLogger.Infof("[sdk server] success update client "+
		"session id %s with req %v to gateway", req.PlayerSessionId, r)
	return &auxproxyservice.AuxProxyResponse{}, nil
}

//玩家移除  改变状态，server session的client session连接数减1
func (g *GrpcServer) RemovePlayerSession(ctx context.Context,
	req *auxproxyservice.RemovePlayerSessionRequest) (*auxproxyservice.AuxProxyResponse, error) {
	//complete client session to gateway
	r := &apis.UpdateClientSessionRequestForAuxProxy{
		State: client_session.StateCompleted,
	}

	_, err := clients.GWClient.UpdateClientSessionState(req.PlayerSessionId, r)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to update client session to gateway for %v", err)
		return &auxproxyservice.AuxProxyResponse{}, fmt.Errorf("failed to update client session to gateway")
	}
	log.SugarLogger.Infof("[sdk server] success update client session "+
		"id %s with req %v to gateway", req.PlayerSessionId, r)
	return &auxproxyservice.AuxProxyResponse{}, nil
}

//更改玩家接入策略
func (g *GrpcServer) UpdatePlayerSessionCreationPolicy(ctx context.Context,
	req *auxproxyservice.UpdatePlayerSessionCreationPolicyRequest) (*auxproxyservice.AuxProxyResponse, error) {

	serverSessionID := req.GetGameServerSessionId()
	newClientSessionCreationPolicyRequest := req.GetNewPlayerSessionCreationPolicy()

	ss, err := clients.GWClient.GetServerSessionByID(serverSessionID)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to get server session from gateway for %v", err)
	}
	r := &apis.UpdateServerSessionRequest{
		Name:                        ss.ServerSession.Name,
		ClientSessionCreationPolicy: newClientSessionCreationPolicyRequest,
		MaxClientSessionNum:         ss.ServerSession.MaxClientSessionNum,
		ProtectionPolicy:            ss.ServerSession.ProtectionPolicy,
		State:                       ss.ServerSession.State,
	}
	_, err = clients.GWClient.UpdateClientSessionCreatePolicy(serverSessionID, r)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] failed to update player SessionCreation policy for %v", err)
		return nil, err
	}
	log.SugarLogger.Infof("[sdk server] success update player session creation policy")
	return &auxproxyservice.AuxProxyResponse{}, nil
}

//获取某个玩家信息 从进程中获取玩家信息
func (g *GrpcServer) DescribePlayerSessions(ctx context.Context,
	req *auxproxyservice.DescribePlayerSessionsRequest) (*auxproxyservice.DescribePlayerSessionsResponse, error) {
	log.SugarLogger.Infof("[sdk server] grpc server receive DescribePlayerSession")

	ans := &auxproxyservice.DescribePlayerSessionsResponse{}
	var css []*auxproxyservice.PlayerSession

	serverSessionID := req.GetGameServerSessionId()

	playerID := req.GetPlayerId()
	playerSessionID := req.GetPlayerSessionId()
	playerSessionStatusFilter := req.PlayerSessionStatusFilter
	limitNum := req.GetLimit()

	nextTokenStr := req.GetNextToken()
	nextToken, err := strconv.Atoi(nextTokenStr)
	if err != nil {
		log.SugarLogger.Errorf("[sdk server] incorrect format of nextToken for %v", err)
		return nil, err
	}

	clientSessionType, err := clients.GWClient.ListClientSessions(serverSessionID, "CREATED_AT%3Adesc", nextToken, int(limitNum))
	if err != nil {
		log.SugarLogger.Infof("[sdk server] can not find client sessions ")
	}
	for _, cs := range clientSessionType.ClientSessions {
		play := auxproxyservice.PlayerSession{}
		play.PlayerId = cs.ClientID
		play.PlayerSessionId = cs.ID
		play.FleetId = cs.FleetID
		play.IpAddress = cs.PublicIP
		play.Port = int32(cs.ClientPort)
		play.PlayerData = cs.ClientData
		play.Status = cs.State
		play.GameServerSessionId = cs.ServerSessionID
		css = append(css, &play)
	}

	//基于playerSessionID进行筛选
	if playerSessionID != "" {
		var cssPlayerSessionID []*auxproxyservice.PlayerSession
		for _, playerSessionMember := range css {
			if playerSessionMember.PlayerSessionId == playerSessionID {
				cssPlayerSessionID = append(cssPlayerSessionID, playerSessionMember)
			}
		}
		css = cssPlayerSessionID
	}

	//基于playerID进行筛选

	if playerID != "" {
		var cssPlayerID []*auxproxyservice.PlayerSession
		for _, playerSessionMember := range css {
			if playerSessionMember.PlayerId == playerID {
				cssPlayerID = append(cssPlayerID, playerSessionMember)
			}
		}
		css = cssPlayerID
	}

	//基于playerSessionStatusFilter进行筛选
	if playerSessionStatusFilter != "" {
		var cssPlayerSessionStatusFilter []*auxproxyservice.PlayerSession
		for _, playerSessionMember := range css {
			if playerSessionMember.Status == playerSessionStatusFilter {
				cssPlayerSessionStatusFilter = append(cssPlayerSessionStatusFilter, playerSessionMember)
			}
		}
		css = cssPlayerSessionStatusFilter
	}

	ans.PlayerSessions = css
	ans.NextToken = req.NextToken

	return ans, nil
}
