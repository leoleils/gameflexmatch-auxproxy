// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package httpserver

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	server_session "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/healthchecker"
	errors2 "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/errors"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/sdk/processservice"
	context2 "context"
	"encoding/json"
	"fmt"
	"github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/context"
	"net/http"
	"sync"
)

type HttpSever struct {
	httpServer *web.HttpServer
	Addr       string
}

// Server http server
var Server *HttpSever

// InitHttpServer init http server
func InitHttpServer(addr string) {
	var once sync.Once
	once.Do(func() {
		// init beego web
		// set this so that we can get request body
		web.BConfig.CopyRequestBody = true
		Server = &HttpSever{
			Addr:       addr,
			httpServer: web.NewHttpSever(),
		}

		// register router
		Server.httpServer.Post("/v1/server-sessions/start", StartServerSession)
		Server.httpServer.Post("/v1/cleanup", StartCleanUp)
		Server.httpServer.Get("/v1/cleanup-state", ShowCleanUpState)
	})
}

// Work let http server work
func (h *HttpSever) Work() {
	go func() {
		h.httpServer.Run(h.Addr)
	}()
}

// Response response
func Response(ctx *context.Context, statusCode int, body interface{}) {
	ctx.Output.SetStatus(statusCode)
	ctx.JSONResp(body)
}

// StartServerSession start server session
func StartServerSession(ctx *context.Context) {
	var ss apis.ServerSession
	err := json.Unmarshal(ctx.Input.RequestBody, &ss)
	if err != nil {
		log.SugarLogger.Errorf("[http server] failed to unmarshal start server session for %v", err)
		errResp := errors2.NewStartServerSessionError(
			fmt.Sprintf("failed to unmarshal start server session for %v", err), http.StatusBadRequest)
		Response(ctx, errResp.HttpCode, errResp)
		return
	}

	process, err := healthchecker.HChecker.ReadProcess(ss.PID)
	if err != nil {
		log.SugarLogger.Errorf("[http server] fetch process id %d from health checker fail for %v", ss.PID, err)
		errResp := errors2.NewStartServerSessionError(
			fmt.Sprintf("fetch process id %d from health checker fail for %v", ss.PID, err),
			http.StatusInternalServerError)
		Response(ctx, errResp.HttpCode, errResp)
		return
	}
	go func() {
		ctx2 := context2.Background()
		joinable := false
		if ss.ClientSessionCreationPolicy == server_session.ClientSessionCreationPolicyAcceptAll {
			joinable = true
		}
		gameProperties := cover2GameProperties(ss.SessionProperties)
		req := &processservice.StartGameServerSessionRequest{
			GameServerSession: &processservice.GameServerSession{
				GameServerSessionId:   ss.ID,
				FleetId:               ss.FleetID,
				Name:                  ss.Name,
				MaxPlayers:            int32(ss.MaxClientSessionNum),
				Joinable:              joinable,
				GameProperties:        gameProperties,
				Port:                  int32(ss.ClientPort),
				IpAddress:             ss.PublicIP,
				GameServerSessionData: ss.SessionData,
			},
		}
		log.SugarLogger.Infof("[http server] fetch process %d start call on start game server session", process.PID)
		_, err = process.Client.OnStartGameServerSession(ctx2, req)
		if err != nil {
			log.SugarLogger.Errorf("[http server] call OnStartGameServerSession failed for %v", err)
		}
	}()

	ctx.Output.SetStatus(http.StatusOK)

}

func cover2GameProperties(ssProperties []apis.KV) []*processservice.GameProperty {
	if len(ssProperties) == 0 {
		return nil
	}
	rsl := make([]*processservice.GameProperty, len(ssProperties))
	for i, kv := range ssProperties {
		rsl[i] = &processservice.GameProperty{
			Key:   kv.Key,
			Value: kv.Value,
		}
	}
	return rsl
}
