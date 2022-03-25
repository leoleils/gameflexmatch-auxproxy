package clean

import (
	"codehub-g.huawei.com/CTO_Technical_Innovation/Edge/nanto/auxproxy/pkg/utils/log"
	"os"
	"path"
	"strings"
)

var AbsPathPrefix = "/local/game/"

func DeleteLogFiles(logFiles []string) error {
	for _, logFile := range logFiles {
		if !ValidLogFile(logFile) {
			log.SugarLogger.Errorf("[clean] invalid log file path %s, deny to delete it", logFile)
			continue
		}
		err := os.RemoveAll(logFile)
		if err != nil {
			return err
		}
	}
	return nil
}

func ValidLogFile(logFile string) bool {
	switch path.IsAbs(logFile) {
	case true:
		if strings.HasPrefix(logFile, AbsPathPrefix) {
			return true
		}
	case false:
	}
	return false
}
