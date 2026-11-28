package mcpxec

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// The pid file: the process ID the server leaves behind for an init script, a
// start-stop tool or systemd's PIDFile= to read. [server] pidfile is the setting,
// MCP_EXEC_PIDFILE the env override and --pidfile the command line, in the precedence
// order the other settings use. An empty setting writes nothing.
//
// The file is written after the daemon fork — a daemonized server's first process is
// gone by then, and the ID a pid file carries is the ID of the process that serves —
// and before the credentials drop, so a root-owned directory is still a directory the
// process can create a file in. It is taken back on the way out of Run.

// WritePIDFile writes this process's ID to the configured path, and logs the path it
// wrote, the way the startup logs the transport and the server name. An empty setting
// has nothing to write and is not an error; a path it cannot write to is, because a
// setting the operator wrote should not fail silently.
func WritePIDFile() error {
	if Cfg.PIDFile == "" {
		return nil
	}

	if err := os.WriteFile(Cfg.PIDFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0644); err != nil {
		return fmt.Errorf("pidfile: %w", err)
	}
	logPrintf("PID file: %s", Cfg.PIDFile)

	return nil
}

// RemovePIDFile takes the file back at shutdown. It removes the file it wrote — one
// holding another process's ID is left alone, since several servers writing one path
// overwrite each other, and the one whose ID is in the file is the one that serves
// there. A file it cannot read is left alone too.
func RemovePIDFile() {
	if Cfg.PIDFile == "" {
		return
	}

	data, err := os.ReadFile(Cfg.PIDFile)
	if err != nil {
		if !os.IsNotExist(err) {
			logPrintf("pidfile %s left alone: %v", Cfg.PIDFile, err)
		}
		return
	}
	if id := strings.TrimSpace(string(data)); id != strconv.Itoa(os.Getpid()) {
		logPrintf("pidfile %s holds %s, not this process (%d) — left alone", Cfg.PIDFile, id, os.Getpid())
		return
	}

	if err := os.Remove(Cfg.PIDFile); err != nil {
		logPrintf("pidfile %s: %v", Cfg.PIDFile, err)
	}
}
