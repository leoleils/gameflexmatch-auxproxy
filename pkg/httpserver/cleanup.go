package httpserver

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/apis"
	app_process "codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/application-gateway/pkg/common/app-process"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/configmanager"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/healthchecker"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/clients"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/sdk/processservice"
	context2 "context"
	"github.com/beego/beego/v2/server/web/context"
	"net/http"
	"time"
)

const (
	CleanUpStateReserved = "RESERVED"
	CleanUpStateCleaning = "CLEANING"
	CleanUpStateFinished = "FINISHED"
)

var state = CleanUpStateReserved

func StartCleanUp(ctx *context.Context) {
	if state == CleanUpStateCleaning || state == CleanUpStateFinished {
		ctx.Output.SetStatus(http.StatusAccepted)
		return
	}

	log.SugarLogger.Infof("[cleaner] start to clean up resources")

	go func() {
		// change state to cleaning
		state = CleanUpStateCleaning

		// stop config manager
		configmanager.ConfMgr.Stop()
		log.SugarLogger.Infof("[cleaner] stop config manager")

		// stop health checker
		healthchecker.HChecker.Stop()
		log.SugarLogger.Infof("[cleaner] stop health checker")

		// update all processes state to terminating
		pros := healthchecker.HChecker.ListProcesses()
		for _, pro := range pros {
			r := &apis.UpdateAppProcessStateRequest{State: app_process.StateTerminating}

			_, err := clients.GWClient.UpdateProcessState(pro.Id, r)
			if err != nil {
				log.SugarLogger.Errorf("[cleaner] failed to update process %d state for %v", pro.PID, err)
			} else {
				log.SugarLogger.Infof("[cleaner] succeed to update process %d state to terminating", pro.PID)
			}
		}

		// invoke OnProcessTerminate func to all processes
		// TODO: modify termination time, x seconds
		defaultTerminationTime := 60
		for _, pro := range pros {
			_, err := pro.Client.OnProcessTerminate(context2.Background(), &processservice.ProcessTerminateRequest{TerminationTime: int64(defaultTerminationTime)})
			if err != nil {
				log.SugarLogger.Errorf("[cleaner] failed to invoke on process %d terminate to process for %v", pro.PID, err)
			} else {
				log.SugarLogger.Infof("[cleaner] succeed to invoke onProcessTerminate to process %d", pro.PID)
			}
		}

		// wait for all processes to be deleted
		ticker := time.NewTicker(30 * time.Second)
		for {
			<-ticker.C
			res, err := clients.GWClient.ListProcesses(configmanager.ConfMgr.Config.InstanceID)
			if err != nil {
				log.SugarLogger.Errorf("[cleaner] failed to list process on instance with id %s for %v", configmanager.ConfMgr.Config.InstanceID, err)
			} else {
				log.SugarLogger.Infof("[cleaner] remaining processes %v", res.AppProcesses)
			}
			nonErrorOrTerminatedProcessesNum := 0
			for _, pro := range res.AppProcesses {
				if pro.State == app_process.StateActivating || pro.State == app_process.StateActive || pro.State == app_process.StateTerminating {
					nonErrorOrTerminatedProcessesNum++
				}
			}
			if nonErrorOrTerminatedProcessesNum == 0 {
				log.SugarLogger.Infof("[cleaner] finish clean task")
				break
			}
		}

		// change state to finished
		state = CleanUpStateFinished
	}()

	ctx.Output.SetStatus(http.StatusOK)
	return
}

func ShowCleanUpState(ctx *context.Context) {
	ctx.JSONResp(ShowCleanUpStateResponse{State: state})
	return
}
