package xray

import (
	"regexp"
	"strings"
	"sync"
	"x-ui/logger"
)

var coreLine = regexp.MustCompile(`^(?:\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)? )?\[(Debug|Info|Notice|Warning|Error|Fatal|Panic)\] (.*)$`)
var crashLine = regexp.MustCompile(`(?m)^(?:panic:|fatal error:|runtime: fatal error:|Unhandled exception:)`)

func NewLogWriter() *LogWriter { return &LogWriter{} }

type LogWriter struct {
	mu       sync.RWMutex
	lastLine string
	partial  string
}

func (w *LogWriter) LastLine() string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.partial != "" {
		return w.partial
	}
	return w.lastLine
}
func (w *LogWriter) record(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	m := coreLine.FindStringSubmatch(line)
	if m == nil {
		w.lastLine = line
		logger.Debug("XRAY: " + line)
		return
	}
	w.lastLine = ""
	msg := "XRAY: " + m[2]
	switch m[1] {
	case "Info":
		logger.Info(msg)
	case "Notice":
		logger.Notice(msg)
	case "Warning":
		logger.Warning(msg)
	case "Error", "Fatal", "Panic":
		logger.Error(msg)
	default:
		logger.Debug(msg)
	}
}
func (w *LogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	text := w.partial + string(p)
	w.partial = ""
	cut := strings.LastIndexByte(text, '\n')
	if cut < 0 {
		if len(text) <= 64<<10 {
			w.partial = text
			return len(p), nil
		}
		cut = len(text) - 1
	}
	complete := text[:cut+1]
	w.partial = text[cut+1:]
	if crashLine.MatchString(complete) {
		if err := writeCrashReport([]byte(complete)); err != nil {
			logger.Error("Unable to write crash report: ", err)
		}
	}
	for line := range strings.SplitSeq(complete, "\n") {
		w.record(line)
	}
	return len(p), nil
}

func (w *LogWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.partial != "" {
		if crashLine.MatchString(w.partial) {
			if err := writeCrashReport([]byte(w.partial)); err != nil {
				logger.Error("Unable to write crash report: ", err)
			}
		}
		w.record(w.partial)
		w.partial = ""
	}
}
