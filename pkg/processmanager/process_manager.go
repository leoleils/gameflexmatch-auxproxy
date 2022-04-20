// Copyright (c) Huawei Technologies Co., Ltd. 2012-2018. All rights reserved.

package processmanager

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type Process struct {
	LaunchPath string
	Parameters string
}

type RunningProcess struct {
	Pid int

	Process
}

type ProcessManager struct {
	ToBeStartedProcess []*Process
	Processes          []*RunningProcess

	ToBeStartedProcessMux sync.RWMutex
	ProcessMux            sync.RWMutex

	Interval time.Duration

	WaitChan chan int
}

// ProcessMgr process manager
var ProcessMgr *ProcessManager

// InitProcessManager init process manager
func InitProcessManager(interval time.Duration) {
	var once sync.Once
	once.Do(func() {
		ProcessMgr = &ProcessManager{
			Interval:              interval,
			ToBeStartedProcessMux: sync.RWMutex{},
			ToBeStartedProcess:    []*Process{},
			WaitChan:              make(chan int, 50), // concurrent process num
			ProcessMux:            sync.RWMutex{},
			Processes:             []*RunningProcess{},
		}
	})
}

// AddToBeStartedProcess add a path and parameters to ToBeStartedProcess queue
func (p *ProcessManager) AddToBeStartedProcess(path, parameters string) {
	p.ToBeStartedProcessMux.Lock()
	defer p.ToBeStartedProcessMux.Unlock()

	p.ToBeStartedProcess = append(p.ToBeStartedProcess, &Process{
		LaunchPath: path,
		Parameters: parameters,
	})

	log.SugarLogger.Infof("[process manager] succeed to add process %s %s to be started processes", path, parameters)
}

// IsProcessExisted judge if process exists
func (p *ProcessManager) IsProcessExisted(pid int) bool {
	p.ProcessMux.RLock()
	defer p.ProcessMux.RUnlock()

	for _, pro := range p.Processes {
		if pro.Pid == pid {
			return true
		}
	}

	return false
}

// GetAllProcesses get all processes
func (p *ProcessManager) GetAllProcesses() []*Process {
	var pros []*Process

	// both check toBeStartedProcesses and Processes
	p.ProcessMux.RLock()
	for _, pro := range p.Processes {
		pros = append(pros, &Process{
			LaunchPath: pro.LaunchPath,
			Parameters: pro.Parameters,
		})
	}
	p.ProcessMux.RUnlock()

	p.ToBeStartedProcessMux.RLock()
	for _, pro := range p.ToBeStartedProcess {
		pros = append(pros, &Process{
			LaunchPath: pro.LaunchPath,
			Parameters: pro.Parameters,
		})
	}
	p.ToBeStartedProcessMux.RUnlock()

	return pros
}

// Work let process manager work
func (p *ProcessManager) Work() {
	go p.receiveWaitSig()

	go p.work()

	log.SugarLogger.Infof("[process manager] succeed to start process manager")
}

func (p *ProcessManager) work() {
	ticker := time.NewTicker(p.Interval)

	firstChan := make(chan bool, 1)
	firstChan <- true

	ctx := context.Background()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case _, ok := <-firstChan:
			if !ok {
				continue
			}
		}

		// start new process
		var newToBeStartedPros []*Process
		p.ToBeStartedProcessMux.Lock()
		for _, toBeStartedPro := range p.ToBeStartedProcess {
			cmd := exec.Command(toBeStartedPro.LaunchPath, strings.Split(toBeStartedPro.Parameters, " ")...)

			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			err := cmd.Start()
			if err != nil {
				log.SugarLogger.Errorf("[process manager] failed to exec command \"%s %s\" for %v",
					toBeStartedPro.LaunchPath, toBeStartedPro.Parameters, err)
				newToBeStartedPros = append(newToBeStartedPros, toBeStartedPro)
				continue
			}

			go wait(cmd, p)

			p.ProcessMux.Lock()
			p.Processes = append(p.Processes, &RunningProcess{
				Pid: cmd.Process.Pid,
				Process: Process{
					LaunchPath: toBeStartedPro.LaunchPath,
					Parameters: toBeStartedPro.Parameters,
				},
			})
			p.ProcessMux.Unlock()

			log.SugarLogger.Infof("[process manager] start process \"%s %s\"",
				toBeStartedPro.LaunchPath, toBeStartedPro.Parameters)
		}
		p.ToBeStartedProcess = newToBeStartedPros
		p.ToBeStartedProcessMux.Unlock()
	}
}

func (p *ProcessManager) receiveWaitSig() {
	for {
		pid := <-p.WaitChan

		log.SugarLogger.Infof("[process manager] received a process exit signal with pid %d", pid)

		index := -1
		p.ProcessMux.Lock()
		for i := range p.Processes {
			if p.Processes[i].Pid == pid {
				index = i
				break
			}
		}
		if index != -1 {
			p.Processes = append(p.Processes[:index], p.Processes[index+1:]...)
		}
		p.ProcessMux.Unlock()
	}
}

func wait(cmd *exec.Cmd, p *ProcessManager) {
	err := cmd.Wait()
	if err != nil {
		log.SugarLogger.Errorf("[process manager] cmd wait error for %v", err)
	}
	p.WaitChan <- cmd.Process.Pid
}
