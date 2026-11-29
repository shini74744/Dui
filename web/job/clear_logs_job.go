package job

import (
	"os"
	"path/filepath"
	"x-ui/logger"
	"x-ui/xray"
)

type ClearLogsJob struct{}

func NewClearLogsJob() *ClearLogsJob { return &ClearLogsJob{} }

// Rotate short-lived IP-limit writers by renaming the inode. Readers can finish
// their existing file; new writers append to the new path. Legacy access-log
// archives remain available to the history reader across upgrades.
func rotateLimitLog(path, previous string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	st, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if !st.Mode().IsRegular() {
			return os.ErrInvalid
		}
		if st.Size() == 0 {
			return nil
		}
		if err = os.Rename(path, previous); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	return f.Close()
}
func (*ClearLogsJob) Run() {
	for _, pair := range [][2]string{{xray.GetIPLimitLogPath(), xray.GetIPLimitLogPath() + ".prev"}, {xray.GetIPLimitBannedLogPath(), xray.GetIPLimitBannedPrevLogPath()}} {
		if err := rotateLimitLog(pair[0], pair[1]); err != nil {
			logger.Warning("Unable to rotate IP-limit log: ", err)
		}
	}
}
