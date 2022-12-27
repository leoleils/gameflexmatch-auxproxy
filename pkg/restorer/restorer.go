// Copyright (c) Huawei Technologies Co., Ltd. 2022-2022. All rights reserved.

// 应用进程恢复
package restorer

import (
	"encoding/json"
	"sync"

	"github.com/mitchellh/go-ps"

	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/apis"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/common"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/configmanager"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/processmanager"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/utils/clients"
	"codehub-g.huawei.com/videocloud/mediaprocesscenter/auxproxy/pkg/utils/log"
)

// Work 启动restorer
func Work() {
	takeOverAppProcesses()
}

func takeOverAppProcesses() {
	// 从gateway获取本节点非terminated的节点
	resp, err := clients.GWClient.ListProcesses(configmanager.ConfMgr.Config.InstanceID)
	if err != nil {
		log.SugarLogger.Errorf("[restorer] failed to fetch all processes for %s", err)
		return
	}

	// 识别error/activating/active的节点中已经是不存在的进程，加入到terminating中等待后续处理
	processes := resp.AppProcesses
	tobeTerminate := make([]apis.AppProcess, 0)
	tobeTakeOver := make([]apis.AppProcess, 0)
	for _, process := range processes {
		if process.State == common.AppProcessStateTerminated {
			continue
		}
		if process.State == common.AppProcessStateTerminating {
			tobeTerminate = append(tobeTerminate, process)
			continue
		}

		// 必须pid和bizpid都存在才可以
		if process.PID == process.BizPID {
			pro, err := ps.FindProcess(process.PID)
			if err != nil || pro == nil {
				log.SugarLogger.Errorf("[restore] failed to find process %d, err %s or no exist", process.PID, err)
				tobeTerminate = append(tobeTerminate, process)
				continue
			} else {
				tobeTakeOver = append(tobeTakeOver, process)
			}
		} else {
			pro, err := ps.FindProcess(process.PID)
			if err != nil || pro == nil {
				log.SugarLogger.Errorf("[restore] failed to find process %d, err %s or no exist", process.PID, err)
				tobeTerminate = append(tobeTerminate, process)
				continue
			}
			pro, err = ps.FindProcess(process.BizPID)
			if err != nil || pro == nil {
				log.SugarLogger.Errorf("[restore] failed to find process %d, err %s or no exist", process.BizPID, err)
				tobeTerminate = append(tobeTerminate, process)
				continue
			}
			tobeTakeOver = append(tobeTakeOver, process)
		}
	}

	var wg sync.WaitGroup
	wg.Add(2) // 2种类型的数据
	// 处理terminating状态的节点
	// 状态不为terminated的设置状态为terminated
	go handleNoExistProcesses(tobeTerminate, &wg)

	// 重新纳管是存活的节点
	go handleExistProcesses(tobeTakeOver, &wg)
	wg.Wait()
	runningProcesses := processmanager.ProcessMgr.GetAllRunningProcesses()
	log.SugarLogger.Infof("[restorer] finish to take over process, the current process size is %d",
		len(runningProcesses))
	for _, pro := range runningProcesses {
		log.SugarLogger.Infof("[restorer] pid: %d, bizpid: %d", pro.Pid, pro.BizPid)
	}
}

func handleNoExistProcesses(processes []apis.AppProcess, wg *sync.WaitGroup) {
	defer wg.Done()

	if len(processes) == 0 {
		log.SugarLogger.Infof("[restorer] there no any process need to terminated")
		return
	} else {
		log.SugarLogger.Infof("[restorer] start to handle terminate process")
	}

	// 直接设置状态为Terminated
	var selfwg sync.WaitGroup
	selfwg.Add(len(processes))
	for _, pro := range processes {
		go func(pro apis.AppProcess) {
			defer selfwg.Done()

			r := &apis.UpdateAppProcessStateRequest{
				State: common.AppProcessStateTerminated,
			}
			_, err := clients.GWClient.UpdateProcessState(pro.ID, r)
			if err != nil {
				log.SugarLogger.Errorf("[restorer] failed to update process %s state to %s for "+
					"%v", pro.ID, common.AppProcessStateTerminated, err)
				return
			}
			log.SugarLogger.Infof("[restorer] suceed to update process %s to state %s ",
				pro.ID, common.AppProcessStateTerminated)
		}(pro)
	}
	selfwg.Wait()
}

// 1. 加入pm管理(pm针对这种游离的需要每10s探测一次，使用一个独立的协程就可以了)
// 2. 手动注册到health checker
func handleExistProcesses(processes []apis.AppProcess, wg *sync.WaitGroup) {
	defer wg.Done()

	if len(processes) == 0 {
		log.SugarLogger.Infof("[restorer] there no any process need to take over")
		return
	} else {
		log.SugarLogger.Infof("[restorer] start to handle take over process")
	}

	var selfwg sync.WaitGroup
	selfwg.Add(len(processes))
	for _, pro := range processes {
		go func(pro apis.AppProcess) {
			defer selfwg.Done()
			var logPath []string
			err := json.Unmarshal([]byte(pro.LogPath), &logPath)
			if err != nil {
				log.SugarLogger.Errorf("[restorer] failed to unmarshal logpath")
				return
			}
			err = processmanager.ProcessMgr.TakeOverRunningProcess(&processmanager.Process{
				LaunchPath: pro.LaunchPath,
				Parameters: pro.Parameters,
				Pid:        pro.PID,
				BizPid:     pro.BizPID,
				Id:         pro.ID,
				Ip:         pro.PublicIP,
				ClientPort: pro.ClientPort,
				GrpcPort:   pro.GrpcPort,
				Status:     pro.State,
				LogPath:    logPath,
			})
			if err != nil {
				log.SugarLogger.Errorf("[restorer] failed to create process to health checker for %v", err)
				return
			}
			log.SugarLogger.Infof("[restoer] success handle existed processes %s", pro.ID)
		}(pro)
	}
	selfwg.Wait()
}
