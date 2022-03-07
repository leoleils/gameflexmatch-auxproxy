package httpserver

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	server_session "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/server-session"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/utils/errors"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/healthchecker"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/sdk/processservice"
	context2 "context"
	"encoding/json"
	"github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/context"
	"net/http"
	"sync"
)

type HttpSever struct {
	Addr       string
	httpServer *web.HttpServer
}

var Server *HttpSever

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
		Server.httpServer.Post("/v1/auxproxy/start-server-session", StartServerSession)
		Server.httpServer.Post("/v1/cleanup", StartCleanUp)
		Server.httpServer.Get("/v1/cleanup-state", ShowCleanUpState)
	})
}

func (h *HttpSever) Work() {
	go func() {
		h.httpServer.Run(h.Addr)
	}()
}

func StartServerSession(ctx *context.Context) {
	var ss apis.ServerSession
	err := json.Unmarshal(ctx.Input.RequestBody, &ss)
	if err != nil {
		log.SugarLogger.Errorf("[http server] failed to unmarshal start server session for %v", err)
		ctx.Output.SetStatus(http.StatusBadRequest)
		ctx.JSONResp(errors.NewBadRequestError())
		return
	}

	process, err := healthchecker.HChecker.ReadProcess(ss.PID)
	if err != nil {
		log.SugarLogger.Errorf("[http server] fetch process id %d from health checker fail for %v", ss.PID, err)
		ctx.Output.SetStatus(http.StatusInternalServerError)
		ctx.JSONResp(errors.NewSystemError())
		return
	}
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
		ctx.Output.SetStatus(http.StatusInternalServerError)
		ctx.JSONResp(errors.NewSystemError())
		return
	}
	ctx.Output.SetStatus(http.StatusOK)

}

func cover2GameProperties(ssProperties string) []*processservice.GameProperty {
	if ssProperties == "" {
		return nil
	}
	var kvs []apis.KV
	err := json.Unmarshal([]byte(ssProperties), &kvs)
	if err != nil {
		log.SugarLogger.Errorf("[http server] cover to gameProperties failed, %v", err)
		return nil
	}
	rsl := make([]*processservice.GameProperty, 0)
	for _, kv := range kvs {
		rsl = append(rsl, &processservice.GameProperty{
			Key:   kv.Key,
			Value: kv.Value,
		})
	}
	return rsl

}
