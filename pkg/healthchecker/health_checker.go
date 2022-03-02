package healthchecker

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/grpc"

	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	app_process "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/app-process"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/processmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/sdk/processservice"
)

type Process struct {
	PID        int
	Id         string
	IP         string
	ClientPort int
	GrpcPort   int
	Status     string
	Client     processservice.GameServerGrpcSdkServiceClient
}

type HealthChecker struct {
	checkInterval time.Duration
	processes     sync.Map
}

var HChecker *HealthChecker

func InitHealthChecker(interval time.Duration) {
	var once sync.Once

	once.Do(func() {
		HChecker = &HealthChecker{
			checkInterval: interval,
			processes:     sync.Map{},
		}
	})
}

func (h *HealthChecker) ReadProcess(pid int) (*Process, error) {
	value, ok := h.processes.Load(pid)
	if !ok {
		return nil, fmt.Errorf("no process with pid %s", pid)
	}

	existedProcess, ok := value.(*Process)
	if !ok {
		return nil, fmt.Errorf("value %v is not a process pointer", value)
	}

	return existedProcess, nil
}

func (h *HealthChecker) CreateProcess(pid int, process *Process) error {
	conn, err := grpc.Dial(fmt.Sprintf("%s:%d", process.IP, process.GrpcPort), grpc.WithInsecure())
	if err != nil {
		return fmt.Errorf("failed to create process client for %v", err)
	}

	cli := processservice.NewGameServerGrpcSdkServiceClient(conn)
	process.Client = cli

	_, err = h.ReadProcess(pid)
	if err != nil {
		h.processes.Store(pid, process)
		return nil
	}

	return fmt.Errorf("failed to create a process for already exists a process with pid %d", process.PID)
}

func (h *HealthChecker) DeleteProcess(pid int) error {
	h.processes.Delete(pid)

	return nil
}

func (h *HealthChecker) Work() {
	go func() {
		ticker := time.NewTicker(h.checkInterval)
		for {
			select {
			case <-ticker.C:
				log.SugarLogger.Infof("[health checker] time to check process status (every %v)", h.checkInterval)
				h.processes.Range(func(key, value interface{}) bool {
					p, ok := value.(*Process)
					if !ok {
						log.SugarLogger.Errorf("[health checker] value %v not a process pointer", value)
						return false
					}

					if p.IP == "" || p.GrpcPort == 0 {
						log.SugarLogger.Errorf("process %v is not ready", p)
						return false
					}

					// check health
					ctx := context.Background()
					res, err := p.Client.OnHealthCheck(ctx, &processservice.HealthCheckRequest{})
					if err != nil {
						log.SugarLogger.Errorf("failed to invoke a health check to process %v for %v", p, err)
						if processmanager.ProcessMgr.IsProcessExisted(p.PID) {
							err := clients.GWClient.DeleteProcess(p.Id)
							if err != nil {
								log.SugarLogger.Errorf("[health checker] failed to delete not running process %v for %v", p, err)
								return false
							}
							h.processes.Delete(p.Id)
						}
						return false
					}

					switch res.HealthStatus {
					case false:
						p.Status = app_process.StateError
					case true:
						p.Status = app_process.StateActive
					}

					r := &apis.UpdateAppProcessRequest{
						State: p.Status,
					}
					_, err = clients.GWClient.UpdateProcess(p.Id, r)
					if err != nil {
						log.SugarLogger.Errorf("[health checker] failed to update process for %v", err)
					}

					log.SugarLogger.Infof("[health checker] suceed to update process %v", p)
					return true
				})
			}
		}
	}()

	log.SugarLogger.Infof("[health checker] succeed to start health checker")
}
