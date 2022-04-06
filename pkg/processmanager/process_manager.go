package processmanager

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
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
	Interval time.Duration

	ToBeStartedProcessMux sync.RWMutex
	ToBeStartedProcess    []*Process

	WaitChan chan int

	ProcessMux sync.RWMutex
	Processes  []*RunningProcess
}

var ProcessMgr *ProcessManager

func InitProcessManager(interval time.Duration) {
	var once sync.Once
	once.Do(func() {
		ProcessMgr = &ProcessManager{
			Interval:              interval,
			ToBeStartedProcessMux: sync.RWMutex{},
			ToBeStartedProcess:    []*Process{},
			WaitChan:              make(chan int, 50),
			ProcessMux:            sync.RWMutex{},
			Processes:             []*RunningProcess{},
		}
	})
}

func (p *ProcessManager) AddToBeStartedProcess(path, parameters string) {
	p.ToBeStartedProcessMux.Lock()
	defer p.ToBeStartedProcessMux.Unlock()

	p.ToBeStartedProcess = append(p.ToBeStartedProcess, &Process{
		LaunchPath: path,
		Parameters: parameters,
	})

	log.SugarLogger.Infof("[process manager] succeed to add process %s %s to be started processes", path, parameters)
}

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

func (p *ProcessManager) GetAllProcesses() []*Process {
	p.ToBeStartedProcessMux.RLock()
	defer p.ToBeStartedProcessMux.RUnlock()
	p.ProcessMux.RLock()
	defer p.ProcessMux.RUnlock()

	var pros []*Process

	// both check toBeStartedProcesses and Processes
	for _, pro := range p.Processes {
		pros = append(pros, &Process{
			LaunchPath: pro.LaunchPath,
			Parameters: pro.Parameters,
		})
	}
	for _, pro := range p.ToBeStartedProcess {
		pros = append(pros, &Process{
			LaunchPath: pro.LaunchPath,
			Parameters: pro.Parameters,
		})
	}

	return pros
}

func (p *ProcessManager) Work() {
	ticker := time.NewTicker(p.Interval)

	firstChan := make(chan bool, 1)
	firstChan <- true

	go p.receiveWaitSig()

	go func() {
		for {
			select {
			case <-ticker.C:
			case <-firstChan:
			}

			// start new process
			var newToBeStartedPros []*Process
			p.ToBeStartedProcessMux.Lock()
			for _, toBeStartedPro := range p.ToBeStartedProcess {
				args := strings.Split(toBeStartedPro.Parameters, " ")
				cmd := exec.Command(toBeStartedPro.LaunchPath, args...)

				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
				err := cmd.Start()
				if err != nil {
					log.SugarLogger.Errorf("[process manager] failed to exec command \"%s %s\" for %v", toBeStartedPro.LaunchPath, toBeStartedPro.Parameters, err)
					newToBeStartedPros = append(newToBeStartedPros, toBeStartedPro)
					continue
				}

				go func() {
					cmd.Wait()
					p.WaitChan <- cmd.Process.Pid
				}()

				p.ProcessMux.Lock()
				p.Processes = append(p.Processes, &RunningProcess{
					Pid: cmd.Process.Pid,
					Process: Process{
						LaunchPath: toBeStartedPro.LaunchPath,
						Parameters: toBeStartedPro.Parameters,
					},
				})
				p.ProcessMux.Unlock()

				log.SugarLogger.Infof("[process manager] start process \"%s %s\"", toBeStartedPro.LaunchPath, toBeStartedPro.Parameters)
			}
			p.ToBeStartedProcess = newToBeStartedPros
			p.ToBeStartedProcessMux.Unlock()
		}
	}()

	log.SugarLogger.Infof("[process manager] succeed to start process manager")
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
