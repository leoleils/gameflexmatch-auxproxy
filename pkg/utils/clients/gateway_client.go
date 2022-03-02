package clients

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/utils/clients"

	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
)

const (
	ProcessV1Path = "/v1/app-processes"
)

type GatewayClient struct {
	Cli         *http.Client
	GatewayAddr string
}

var GWClient *GatewayClient

func InitGatewayClient(addr string) {
	var once sync.Once

	once.Do(func() {
		GWClient = &GatewayClient{
			Cli:         NewHttpsClientWithoutCerts(),
			GatewayAddr: addr,
		}
	})
}

func (g *GatewayClient) RegisterProcess(r *apis.RegisterAppProcessRequest) (*apis.RegisterAppProcessResponse, error) {
	data, err := json.Marshal(r)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to marshal register app process request for %v", err)
		return nil, err
	}

	req, err := clients.NewRequest("POST", fmt.Sprintf("http://%s%s", g.GatewayAddr, ProcessV1Path), map[string][]string{}, bytes.NewReader(data))
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to create register app process request for %v", err)
		return nil, err
	}

	code, buf, _, err := clients.DoRequest(g.Cli, req)
	if err != nil || code != http.StatusOK {
		log.SugarLogger.Errorf("[gateway client] failed to do register app process request, status code %d error %v", code, err)
		return nil, err
	}

	var res apis.RegisterAppProcessResponse
	err = json.Unmarshal(buf, &res)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to unmarshal register response for %v", err)
		return nil, err
	}

	return &res, nil
}

func (g *GatewayClient) UpdateProcess(id string, r *apis.UpdateAppProcessRequest) (*apis.UpdateAppProcessResponse, error) {
	data, err := json.Marshal(r)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to marshal update app process request for %v", err)
		return nil, err
	}

	req, err := clients.NewRequest("PUT", fmt.Sprintf("http://%s%s/%s", g.GatewayAddr, ProcessV1Path, id), map[string][]string{}, bytes.NewReader(data))
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to create update app process request for %v", err)
		return nil, err
	}

	code, buf, _, err := clients.DoRequest(g.Cli, req)
	if err != nil || code != http.StatusOK {
		log.SugarLogger.Errorf("[gateway client] failed to do update app process request, status code %d error %v", code, err)
		return nil, err
	}

	var res apis.UpdateAppProcessResponse
	err = json.Unmarshal(buf, &res)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to unmarshal update app process response for %v", err)
		return nil, err
	}

	return &res, nil
}

func (g *GatewayClient) DeleteProcess(id string) error {
	req, err := clients.NewRequest("DELETE", fmt.Sprintf("http://%s%s/%s", g.GatewayAddr, ProcessV1Path, id), map[string][]string{}, nil)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to create delete app process request for %v", err)
		return err
	}

	code, _, _, err := clients.DoRequest(g.Cli, req)
	if err != nil || code != http.StatusOK {
		log.SugarLogger.Errorf("[gateway client] failed to do delete app process request, status code %d error %v", code, err)
		return err
	}

	return nil
}

func (g *GatewayClient) ListProcesses(instanceID string) (*apis.ListAppProcessesResponse, error) {
	req, err := clients.NewRequest("GET", fmt.Sprintf("http://%s%s?instance_id=%s&offset=0&limit=50&sort=%s", g.GatewayAddr, ProcessV1Path, instanceID, "CREATED_AT%3Adesc"), map[string][]string{}, nil)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to create list app process request for %v", err)
		return nil, err
	}

	code, buf, _, err := clients.DoRequest(g.Cli, req)
	if err != nil || code != http.StatusOK {
		log.SugarLogger.Errorf("[gateway client] failed to do list app process request, status code %d error %v", code, err)
		return nil, err
	}

	var res apis.ListAppProcessesResponse
	err = json.Unmarshal(buf, &res)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to unmarshal list app process response for %v", err)
		return nil, err
	}

	return &res, nil
}

func (g *GatewayClient) UpdateServerSessionState(id string, r *apis.UpdateServerSessionRequestForAuxProxy) (*apis.UpdateServerSessionResponse, error) {
	data, err := json.Marshal(r)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to marshal update server sesion request for %v", err)
		return nil, err
	}

	url := fmt.Sprintf("http://%s/v1/server-sessions/%s/state", g.GatewayAddr, id)
	log.SugarLogger.Infof("[gateway client] update server sesssionstatete url %s", url)
	req, err := clients.NewRequest("PUT", url, map[string][]string{}, bytes.NewReader(data))
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to create update server session request for %v", err)
		return nil, err
	}

	code, buf, _, err := clients.DoRequest(g.Cli, req)
	if err != nil || code != http.StatusOK {
		log.SugarLogger.Errorf("[gateway client] failed to do update server session request, status code %d error %v", code, err)
		return nil, err
	}

	var res apis.UpdateServerSessionResponse
	err = json.Unmarshal(buf, &res)
	if err != nil {
		log.SugarLogger.Errorf("[gateway client] failed to unmarshal update server session response for %v", err)
		return nil, err
	}

	return &res, nil
}
