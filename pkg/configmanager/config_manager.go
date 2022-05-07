// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package configmanager

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/processmanager"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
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
func InitConfigManager(gatewayAddr, auxProxyPortStr, cmdFleetId, scalingGroupId string, interval time.Duration) (retErr error) {
	once := sync.Once{}
	once.Do(func() {
		// get fleet id
		fleetID, gwAddr, sgID, err := getFleetIDAndGWAddrAndScalingGroupID()
		if err != nil {
			retErr = fmt.Errorf("[config manager] failed to get fleet id, gateway address, sg id for %v", err)
			return
		}
		if gatewayAddr != "" {
			gwAddr = gatewayAddr
		}

		if cmdFleetId != "" {
			fleetID = cmdFleetId
		}

		if scalingGroupId != "" {
			sgID = scalingGroupId
		}

		// get instance id
		instanceID, err := getInstanceID()
		if err != nil {
			retErr = fmt.Errorf("[config manager] failed to get instance id for %v", err)
			return
		}

		// get public ip
		publicIP, err := getPublicIPOrPrivateIP(publicIPType)
		if err != nil {
			retErr = fmt.Errorf("[config manager] failed to get public ip for %v", err)
			return
		}

		// get private ip
		privateIP, err := getPublicIPOrPrivateIP(privateIPType)
		if err != nil {
			retErr = fmt.Errorf("[config manager] failed to get private ip for %v", err)
			return
		}

		auxProxyPort, err := strconv.Atoi(auxProxyPortStr)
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

	firstChan := make(chan bool, 1)
	firstChan <- true

	once := sync.Once{}

	for {
		select {
		case <-ticker.C:
		case <-firstChan:
		case <-c.StopChan:
			log.SugarLogger.Infof("[config manager] get config stopped")
			return
		}
		log.SugarLogger.Infof("[config manager] time to check configuration (every %v)", c.Interval)
		req, err := clients.NewRequest("GET", c.RuntimeConfigurationQueryPath, map[string][]string{}, nil)
		if err != nil {
			log.SugarLogger.Errorf("[config manager] failed to get runtime config for %v", err)
			continue
		}

		code, buf, _, err := clients.DoRequest(c.HttpClient, req)
		if err != nil || code != http.StatusOK {
			log.SugarLogger.Errorf("[config manager] failed to get runtime config status code %d error %v",
				code, err)
			continue
		}

		var rtcResp apis.ShowInstanceConfigurationResponse
		err = json.Unmarshal(buf, &rtcResp)
		if err != nil {
			log.SugarLogger.Errorf("[config manager] failed to unmarshal runtime config for %v", err)
			continue
		}

		c.Config.InstanceConfig = rtcResp.InstanceConfiguration

		once.Do(func() {
			c.ConfigGetChan <- true
		})

		log.SugarLogger.Infof("[config manager] has config %v", c)

		addToBeStartedProcessesToProcessManager(c.Config.InstanceConfig.RuntimeConfiguration.ProcessConfiguration)
	}
}

func getFleetIDAndGWAddrAndScalingGroupID() (string, string, string, error) {
	cli := clients.NewHttpsClientWithoutCerts()

	req, err := clients.NewRequest("GET", "http://169.254.169.254/openstack/latest/user_data", map[string][]string{}, nil)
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

	req, err := clients.NewRequest("GET", "http://169.254.169.254/openstack/latest/meta_data.json", map[string][]string{}, nil)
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
		url = fmt.Sprintf("http://169.254.169.254/latest/meta-data/%s", "public-ipv4")
	case privateIPType:
		url = fmt.Sprintf("http://169.254.169.254/latest/meta-data/%s", "local-ipv4")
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

func addToBeStartedProcessesToProcessManager(pcs []apis.ProcessConfiguration) {
	var toBeStartedProcesses []processmanager.Process

	log.SugarLogger.Infof("[config manager] check existed processes")

	// get to be started process, do not care about additional running process
	existedProcesses := processmanager.ProcessMgr.GetAllProcesses()
	newExistedProcesses := existedProcesses[:]
	for _, pc := range pcs {
		for i := 0; i < pc.ConcurrentExecutions; i++ {
			findFlag := false
			findIndex := -1

			findFlag, findIndex = checkExistedProcess(newExistedProcesses, pc.LaunchPath, pc.Parameters)

			if findFlag {
				newExistedProcesses = append(newExistedProcesses[:findIndex], newExistedProcesses[findIndex+1:]...)
			} else {
				toBeStartedProcesses = append(toBeStartedProcesses, processmanager.Process{
					LaunchPath: pc.LaunchPath,
					Parameters: pc.Parameters,
				})
			}
		}
	}

	log.SugarLogger.Infof("[config manager] such processes %v will be started", toBeStartedProcesses)

	for _, toBeStartedPro := range toBeStartedProcesses {
		processmanager.ProcessMgr.AddToBeStartedProcess(toBeStartedPro.LaunchPath, toBeStartedPro.Parameters)
	}
}

func checkExistedProcess(newExistedProcesses []*processmanager.Process, LaunchPath, Parameters string) (bool, int) {
	for i, existedPro := range newExistedProcesses {
		log.SugarLogger.Infof("[config manager] compare pc %s %s with existed pc %s %s",
			LaunchPath, Parameters, existedPro.LaunchPath, existedPro.Parameters)
		if existedPro.LaunchPath == LaunchPath && existedPro.Parameters == Parameters {
			return true, i
		}
	}
	return false, -1
}
