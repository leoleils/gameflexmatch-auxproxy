package configmanager

import (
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

type ShowRuntimeConfigurationResponse struct {
	RuntimeConfiguration RuntimeConfiguration `json:"runtime_configuration"`
}

type RuntimeConfiguration struct {
	ServerSessionActivationTimeoutSeconds int                    `json:"server_session_activation_timeout_seconds"`
	ProcessConfigurations                 []ProcessConfiguration `json:"process_configurations"`
}

type ProcessConfiguration struct {
	LaunchPath           string `json:"launch_path"`
	Parameters           string `json:"parameters"`
	ConcurrentExecutions int    `json:"concurrent_executions"`
}

type Config struct {
	FleetID       string
	InstanceID    string
	PublicIP      string
	PrivateIP     string
	RuntimeConfig RuntimeConfiguration
}

type ConfigManager struct {
	HttpClient                    *http.Client
	Interval                      time.Duration
	GatewayAddr                   string
	AuxProxyPort                  int
	RuntimeConfigurationQueryPath string

	ConfigGetFlag bool
	Config        Config

	StopChan chan int
}

var ConfMgr *ConfigManager

func InitConfigManager(gatewayAddr string, auxProxyPortStr string, interval time.Duration) error {
	if gatewayAddr == "" {
		return fmt.Errorf("empty gateway address")
	}

	var retErr error

	once := sync.Once{}
	once.Do(func() {
		client := clients.NewHttpsClientWithoutCerts()

		// get fleet id
		fleetID, err := getFleetID()
		if err != nil {
			retErr = fmt.Errorf("[config manager] failed to get fleet id for %v", err)
			return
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
			HttpClient:                    client,
			Interval:                      interval,
			GatewayAddr:                   gatewayAddr,
			AuxProxyPort:                  auxProxyPort,
			RuntimeConfigurationQueryPath: fmt.Sprintf("http://%s/v1/runtime-configuration/%s", gatewayAddr, fleetID),
			ConfigGetFlag:                 false,
			Config: Config{
				FleetID:       fleetID,
				InstanceID:    instanceID,
				PublicIP:      publicIP,
				PrivateIP:     privateIP,
				RuntimeConfig: RuntimeConfiguration{},
			},
			StopChan: make(chan int),
		}
	})

	return retErr
}

func (c *ConfigManager) Stop() {
	c.StopChan <- 1
}

func (c *ConfigManager) Work() {
	ticker := time.NewTicker(c.Interval)

	firstChan := make(chan bool, 1)
	firstChan <- true

	go func() {
		for {
			select {
			case <-ticker.C:
			case <-firstChan:
			case <-c.StopChan:
				log.SugarLogger.Infof("[config manager] get config stopped")
				return
			}

			req, err := clients.NewRequest("GET", c.RuntimeConfigurationQueryPath, map[string][]string{}, nil)
			if err != nil {
				log.SugarLogger.Errorf("[config manager] failed to get runtime config for %v", err)
				continue
			}

			code, buf, _, err := clients.DoRequest(c.HttpClient, req)
			if err != nil || code != http.StatusOK {
				log.SugarLogger.Errorf("[config manager] failed to get runtime config status code %d error %v", code, err)
				continue
			}

			var rtcResp ShowRuntimeConfigurationResponse
			err = json.Unmarshal(buf, &rtcResp)
			if err != nil {
				log.SugarLogger.Errorf("[config manager] failed to unmarshal runtime config for %v", err)
				continue
			}

			c.Config.RuntimeConfig = rtcResp.RuntimeConfiguration

			c.ConfigGetFlag = true

			log.SugarLogger.Infof("[config manager] has config %v", c)

			addToBeStartedProcessesToProcessManager(c.Config.RuntimeConfig.ProcessConfigurations)
		}
	}()
}

func getFleetID() (string, error) {
	cli := clients.NewHttpsClientWithoutCerts()

	req, err := clients.NewRequest("GET", "http://169.254.169.254/openstack/latest/user_data", map[string][]string{}, nil)
	if err != nil {
		return "", err
	}

	code, buf, _, err := clients.DoRequest(cli, req)
	if err != nil || code != http.StatusOK {
		return "", fmt.Errorf("code %d or err %v", code, err)
	}

	var fleetIDStruct struct {
		FleetID string `json:"fleet_id"`
	}

	err = json.Unmarshal(buf, &fleetIDStruct)
	if err != nil {
		return "", err
	}

	return fleetIDStruct.FleetID, nil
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

func addToBeStartedProcessesToProcessManager(pcs []ProcessConfiguration) {
	var toBeStartedProcesses []processmanager.Process

	log.SugarLogger.Infof("[config manager] check existed processes")

	// get to be started process, do not care about additional running process
	existedProcesses := processmanager.ProcessMgr.GetAllProcesses()
	newExistedProcesses := existedProcesses[:]
	for _, pc := range pcs {
		for i := 0; i < pc.ConcurrentExecutions; i++ {
			findFlag := false
			findIndex := -1

			for i, existedPro := range newExistedProcesses {
				log.SugarLogger.Infof("[config manager] compare pc %s %s with existed pc %s %s", pc.LaunchPath, pc.Parameters, existedPro.LaunchPath, existedPro.Parameters)
				if existedPro.LaunchPath == pc.LaunchPath && existedPro.Parameters == pc.Parameters {
					findFlag = true
					findIndex = i
					break
				}
			}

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
