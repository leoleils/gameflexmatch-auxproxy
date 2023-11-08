// Copyright (c) Huawei Technologies Co., Ltd. 2022-2022. All rights reserved.

// 应用进程状态定义
package common

const (
	AppProcessStateActivating  = "ACTIVATING"
	AppProcessStateActive      = "ACTIVE"
	AppProcessStateTerminating = "TERMINATING"
	AppProcessStateTerminated  = "TERMINATED"
	AppProcessStateError       = "ERROR"
)

const AppProcessIDPrefix = "app-process-"

const DefaultMaxRetry = 3
const DefaultWaitSecond = 5
const DefaultSecondlBeforeParseDomainName = 30
