package xray

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"
	"x-ui/core/xray/connectiontime"
	"x-ui/logger"
)

// Only the managed core inherits this pipe. An older core leaves it unused.
func (p *process) timingPipe(cmd *exec.Cmd) (*os.File, *os.File) {
	if runtime.GOOS == "windows" || p.SaveConnectionTimes == nil {
		return nil, nil
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		logger.Warning("TCP connection timing pipe: ", err)
		return nil, nil
	}
	cmd.Env = append(cmd.Environ(), "DUI_CONNECTION_TIME_FD="+strconv.Itoa(3+len(cmd.ExtraFiles)))
	cmd.ExtraFiles = append(cmd.ExtraFiles, writer)
	return reader, writer
}

func (p *process) readConnectionTimes(r *os.File) {
	defer r.Close()
	dec := json.NewDecoder(r)
	var hello string
	if err := dec.Decode(&hello); err != nil || hello != "dui-connection-time-v1" {
		return
	}
	p.timingActive.Store(true)
	defer p.timingActive.Store(false)
	for {
		var rows []connectiontime.Delta
		if err := dec.Decode(&rows); err != nil {
			if !errors.Is(err, io.EOF) {
				logger.Warning("TCP connection timing stream: ", err)
			}
			return
		}
		if len(rows) == 0 || len(rows) > 128 {
			return
		}
		var err error
		for i := 0; i < 3; i++ {
			if err = p.SaveConnectionTimes(rows); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err != nil {
			logger.Error("Cannot save TCP connection times: ", err)
			return
		}
	}
}

func (p *Process) ConnectionTimingActive() bool { return p.timingActive.Load() }
