// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package healthchecker

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	app_process "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/processmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clean"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/grpc"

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
	LogPath    []string
	Client     processservice.GameServerGrpcSdkServiceClient
}

type HealthChecker struct {
	checkInterval time.Duration
	processes     sync.Map

	stopChan chan int
}

// HChecker health checker
var HChecker *HealthChecker

// InitHealthChecker init health checker
func InitHealthChecker(interval time.Duration) {
	var once sync.Once

	once.Do(func() {
		HChecker = &HealthChecker{
			checkInterval: interval,
			processes:     sync.Map{},
			stopChan:      make(chan int),
		}
	})
}

// ReadProcess read a process with its pid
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

// ListProcesses list all processes
func (h *HealthChecker) ListProcesses() []*Process {
	var pros []*Process

	h.processes.Range(func(key, value interface{}) bool {
		pro, ok := value.(*Process)
		if !ok {
			fmt.Errorf("value %v is not a process pointer", value)
		}

		pros = append(pros, pro)

		return true
	})

	return pros
}

// CreateProcess create a process
func (h *HealthChecker) CreateProcess(pid int, process *Process) error {
	conn, err := grpc.Dial(fmt.Sprintf("%s:%d", "localhost", process.GrpcPort), grpc.WithInsecure())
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

// DeleteProcess delete a process with pid
func (h *HealthChecker) DeleteProcess(pid int) error {
	h.processes.Delete(pid)

	return nil
}

// Stop stops health check
func (h *HealthChecker) Stop() {
	h.stopChan <- 1
}

// Work let health checker work
func (h *HealthChecker) Work() {
	go func() {
		ticker := time.NewTicker(h.checkInterval)
		for {
			select {
			case <-ticker.C:
			case <-h.stopChan:
				log.SugarLogger.Infof("[health checker] health check stopped")
				return
			}
			log.SugarLogger.Infof("[health checker] time to check process status (every %v)", h.checkInterval)
			h.processes.Range(func(key, value interface{}) bool {
				p, ok := value.(*Process)
				if !ok {
					log.SugarLogger.Errorf("[health checker] value %v not a process pointer", value)
					return true
				}

				// check health
				ctx := context.Background()
				res, err := p.Client.OnHealthCheck(ctx, &processservice.HealthCheckRequest{})
				if err != nil {
					log.SugarLogger.Errorf("failed to invoke a health check to process %v for %v", p, err)
					h.cleanProcess(p)
					return false
				}

				switch res.HealthStatus {
				case false:
					p.Status = app_process.AppProcessStateError
				case true:
					p.Status = app_process.AppProcessStateActive
				}

				r := &apis.UpdateAppProcessStateRequest{
					State: p.Status,
				}
				_, err = clients.GWClient.UpdateProcessState(p.Id, r)
				if err != nil {
					log.SugarLogger.Errorf("[health checker] failed to update process state for %v", err)
				}

				log.SugarLogger.Infof("[health checker] suceed to update process state %v", p)
				return true
			})
		}
	}()

	log.SugarLogger.Infof("[health checker] succeed to start health checker")
}

func (h *HealthChecker) cleanProcess(p *Process) {
	if !processmanager.ProcessMgr.IsProcessExisted(p.PID) {
		r := &apis.UpdateAppProcessStateRequest{State: app_process.AppProcessStateTerminated}
		_, err := clients.GWClient.UpdateProcessState(p.Id, r)
		if err != nil {
			log.SugarLogger.Errorf("[health checker] set process %v to terminated to gateway", p)
		}
		err = clean.DeleteLogFiles(p.LogPath)
		if err != nil {
			log.SugarLogger.Errorf("[health checker] failed to clean process %v logs for %v", p, err)
		}
		h.processes.Delete(p.PID)
	}
}
