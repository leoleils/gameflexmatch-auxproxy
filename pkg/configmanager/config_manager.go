// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package configmanager

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/config"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/apis"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/utils/clients"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/utils/log"
)

const (
	publicIPType  = "public"
	privateIPType = "private"
)

type Config struct {
	FleetID        string
	ScalingGroupID string
	InstanceID     string
	PublicIP       string
	PrivateIP      string
	InstanceConfig apis.InstanceConfiguration
}

type ConfigManager struct {
	HttpClient                    *http.Client
	Interval                      time.Duration
	GatewayAddr                   string
	AuxProxyPort                  int
	RuntimeConfigurationQueryPath string

	ConfigGetChan chan bool
	Config        Config

	StopChan chan int
}

var ConfMgr *ConfigManager

// InitConfigManager init config manager
func InitConfigManager(interval time.Duration) (retErr error) {
	once := sync.Once{}
	once.Do(func() {
		// get fleet id
		fleetID, gwAddr, sgID, err := getFleetIDAndGWAddrAndScalingGroupID()
		if err != nil {
			retErr = fmt.Errorf("[config manager] failed to get fleet id, gateway address, sg id for %v", err)
			return
		}
		if config.Opts.GatewayAddr != "" {
			gwAddr = config.Opts.GatewayAddr
		}

		if config.Opts.CmdFleetId != "" {
			fleetID = config.Opts.CmdFleetId
		}

		if config.Opts.ScalingGroupId != "" {
			sgID = config.Opts.ScalingGroupId
		}

		instanceID, publicIP, privateIP, err := parseParam()
		if err != nil {
			retErr = err
			return
		}
		auxProxyPort, err := strconv.Atoi(config.Opts.AuxProxyAddr)
		if err != nil {
			retErr = fmt.Errorf("[config manager] failed to convert auxproxy port to int for %v", err)
			return
		}

		ConfMgr = &ConfigManager{
			HttpClient:                    clients.NewHttpsClientWithoutCerts(),
			Interval:                      interval,
			GatewayAddr:                   gwAddr,
			AuxProxyPort:                  auxProxyPort,
			RuntimeConfigurationQueryPath: fmt.Sprintf("http://%s/v1/instance-scaling-group/%s/instance-configuration", gwAddr, sgID),
			ConfigGetChan:                 make(chan bool),
			Config: Config{
				FleetID:        fleetID,
				ScalingGroupID: sgID,
				InstanceID:     instanceID,
				PublicIP:       publicIP,
				PrivateIP:      privateIP,
				InstanceConfig: apis.InstanceConfiguration{},
			},
			StopChan: make(chan int),
		}
	})

	return
}

func parseParam() (string, string, string, error) {
	// get instance id
	instanceID, err := getInstanceID()
	if err != nil {
		return "", "", "", fmt.Errorf("[config manager] failed to get instance id for %v", err)
	}

	// get public ip
	publicIP, err := getPublicIPOrPrivateIP(publicIPType)
	if err != nil {
		return "", "", "", fmt.Errorf("[config manager] failed to get public ip for %v", err)
	}

	// get private ip
	privateIP, err := getPublicIPOrPrivateIP(privateIPType)
	if err != nil {
		return "", "", "", fmt.Errorf("[config manager] failed to get private ip for %v", err)
	}
	return instanceID, publicIP, privateIP, nil
}

// Stop stops config work
func (c *ConfigManager) Stop() {
	c.StopChan <- 1
}

// Work let config manager work
func (c *ConfigManager) Work() {
	go c.work()
}

func (c *ConfigManager) work() {
	ticker := time.NewTicker(c.Interval)

	c.fetchConfiguration()
	c.ConfigGetChan <- true

	for {
		select {
		case <-ticker.C:
			c.fetchConfiguration()
		case <-c.StopChan:
			log.SugarLogger.Infof("[config manager] get config stopped")
			return
		}
	}
}

func (c *ConfigManager) fetchConfiguration() {
	log.SugarLogger.Infof("[config manager] time to check configuration (every %v)", c.Interval)
	req, err := clients.NewRequest("GET", c.RuntimeConfigurationQueryPath, map[string][]string{}, nil)
	if err != nil {
		log.SugarLogger.Errorf("[config manager] failed to get runtime config for %v", err)
		return
	}

	code, buf, _, err := clients.DoRequest(c.HttpClient, req)
	if err != nil || code != http.StatusOK {
		log.SugarLogger.Errorf("[config manager] failed to get runtime config status code %d error %v",
			code, err)
		return
	}

	var rtcResp apis.ShowInstanceConfigurationResponse
	err = json.Unmarshal(buf, &rtcResp)
	if err != nil {
		log.SugarLogger.Errorf("[config manager] failed to unmarshal runtime config for %v", err)
		return
	}

	c.Config.InstanceConfig = rtcResp.InstanceConfiguration

	log.SugarLogger.Infof("[config manager] has config %+v", c)
}

func getFleetIDAndGWAddrAndScalingGroupID() (string, string, string, error) {
	cli := clients.NewHttpsClientWithoutCerts()

	req, err := clients.NewRequest("GET",
		fmt.Sprintf("%s/openstack/latest/user_data", config.Opts.CloudPlatformAddr),
		map[string][]string{}, nil)
	if err != nil {
		return "", "", "", err
	}

	code, buf, _, err := clients.DoRequest(cli, req)
	if err != nil || code != http.StatusOK {
		return "", "", "", fmt.Errorf("code %d or err %v", code, err)
	}

	var fleetIDStruct struct {
		FleetID        string `json:"fleet_id"`
		GatewayAddress string `json:"gateway_address"`
		ScalingGroupID string `json:"scaling_group_id"`
	}

	err = json.Unmarshal(buf, &fleetIDStruct)
	if err != nil {
		return "", "", "", err
	}

	return fleetIDStruct.FleetID, fleetIDStruct.GatewayAddress, fleetIDStruct.ScalingGroupID, nil
}

func getInstanceID() (string, error) {
	cli := clients.NewHttpsClientWithoutCerts()

	req, err := clients.NewRequest("GET",
		fmt.Sprintf("%s/openstack/latest/meta_data.json", config.Opts.CloudPlatformAddr),
		map[string][]string{}, nil)
	if err != nil {
		return "", err
	}

	code, buf, _, err := clients.DoRequest(cli, req)
	if err != nil || code != http.StatusOK {
		return "", fmt.Errorf("code %d or err %v", code, err)
	}

	var instanceIDStruct struct {
		InstanceID string `json:"uuid"`
	}

	err = json.Unmarshal(buf, &instanceIDStruct)
	if err != nil {
		return "", err
	}

	return instanceIDStruct.InstanceID, nil
}

func getPublicIPOrPrivateIP(ipType string) (string, error) {
	cli := clients.NewHttpsClientWithoutCerts()

	var url string

	switch ipType {
	case publicIPType:
		url = fmt.Sprintf("%s/latest/meta-data/%s", config.Opts.CloudPlatformAddr, "public-ipv4")
	case privateIPType:
		url = fmt.Sprintf("%s/latest/meta-data/%s", config.Opts.CloudPlatformAddr, "local-ipv4")
	default:
		return "", fmt.Errorf("error ip type")
	}

	req, err := clients.NewRequest("GET", url, map[string][]string{}, nil)
	if err != nil {
		return "", err
	}

	code, buf, _, err := clients.DoRequest(cli, req)
	if err != nil || code != http.StatusOK {
		return "", fmt.Errorf("code %d or err %v", code, err)
	}

	return string(buf), nil
}
