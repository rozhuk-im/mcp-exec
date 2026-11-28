package mcpxec_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	mcpxec "github.com/mcp-exec/src"
)

// Tests for the pid file and for the command line as the top of the precedence order:
// [server] pidfile, MCP_EXEC_PIDFILE as its env override and --pidfile, --user and --group
// for the two settings that already had a section and an env var, and --daemon for the
// switch — an unwritten switch has no opinion, so it must not reset what the env or the
// file settled. main parses the flags and LoadConfig applies what it parsed last, so the
// tests hand LoadConfig the same values main would hand it — package main is not a test
// package. The writing and the taking back are here too, as far as they go without a
// platform call.

// cliFlagsForTest pins the process-wide flag values for one test and restores them
// afterwards (the tests share them, as they share the config).
func cliFlagsForTest(t *testing.T, flags mcpxec.CommandLineFlags) {
	t.Helper()

	old := mcpxec.CliFlags
	t.Cleanup(func() { mcpxec.CliFlags = old })
	mcpxec.CliFlags = flags
}

// pidfilePath points the setting at a file in the test's own directory.
func pidfilePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "mcp-exec.pid")
}

func TestServerSectionReadsPidfile(t *testing.T) {
	configForTest(t)
	t.Setenv("MCP_EXEC_PIDFILE", "") // pin the env override so the assertion below holds
	path := iniFile(t, "[server]\nport = 9999\npidfile = /var/run/mcp-exec.pid\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.PIDFile != "/var/run/mcp-exec.pid" {
		t.Errorf("[server] pidfile must reach the config, got %q", mcpxec.Cfg.PIDFile)
	}
	if mcpxec.Cfg.Port != 9999 {
		t.Errorf("the new key must not confuse the reader, port should stay 9999, got %d", mcpxec.Cfg.Port)
	}
}

func TestEnvPidfileOverridesTheSection(t *testing.T) {
	configForTest(t)
	t.Setenv("MCP_EXEC_PIDFILE", "/var/run/env.pid")
	path := iniFile(t, "[server]\npidfile = /var/run/section.pid\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.PIDFile != "/var/run/env.pid" {
		t.Errorf("MCP_EXEC_PIDFILE beats the section, got %q", mcpxec.Cfg.PIDFile)
	}
}

func TestCommandLineBeatsEnvAndFile(t *testing.T) {
	configForTest(t)
	daemonFlag := true
	cliFlagsForTest(t, mcpxec.CommandLineFlags{
		User:    "flag-user",
		Group:   "flag-group",
		PIDFile: "/var/run/flag.pid",
		Daemon:  &daemonFlag,
	})
	t.Setenv("MCP_EXEC_USER", "env-user")
	t.Setenv("MCP_EXEC_GROUP", "env-group")
	t.Setenv("MCP_EXEC_PIDFILE", "/var/run/env.pid")
	t.Setenv("MCP_EXEC_DAEMON", "false")
	path := iniFile(t, "[server]\npidfile = /var/run/section.pid\ndaemon = false\n\n[security]\nuser = section-user\ngroup = section-group\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.RunAsUser != "flag-user" {
		t.Errorf("--user is the top of the order, got %q", mcpxec.Cfg.RunAsUser)
	}
	if mcpxec.Cfg.RunAsGroup != "flag-group" {
		t.Errorf("--group is the top of the order, got %q", mcpxec.Cfg.RunAsGroup)
	}
	if mcpxec.Cfg.PIDFile != "/var/run/flag.pid" {
		t.Errorf("--pidfile is the top of the order, got %q", mcpxec.Cfg.PIDFile)
	}
	if !mcpxec.Cfg.Daemon {
		t.Errorf("--daemon is the top of the order, got %v", mcpxec.Cfg.Daemon)
	}
}

func TestDaemonFlagFalseIsAnOpinionToo(t *testing.T) {
	configForTest(t)
	daemonFalse := false
	cliFlagsForTest(t, mcpxec.CommandLineFlags{Daemon: &daemonFalse})
	t.Setenv("MCP_EXEC_DAEMON", "true")
	path := iniFile(t, "[server]\ndaemon = true\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.Daemon {
		t.Errorf("a switch written as false is an opinion too, got %v", mcpxec.Cfg.Daemon)
	}
}

func TestFlagsNotGivenLeaveWhatTheEnvOrTheFileSettled(t *testing.T) {
	configForTest(t)
	cliFlagsForTest(t, mcpxec.CommandLineFlags{})
	t.Setenv("MCP_EXEC_USER", "env-user")
	t.Setenv("MCP_EXEC_PIDFILE", "") // pin the env overrides — the file settles the rest
	t.Setenv("MCP_EXEC_DAEMON", "")
	path := iniFile(t, "[server]\npidfile = /var/run/section.pid\ndaemon = true\n\n[security]\nuser = section-user\ngroup = section-group\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.RunAsUser != "env-user" {
		t.Errorf("a flag that was not given must not touch what the env settled, got %q", mcpxec.Cfg.RunAsUser)
	}
	if mcpxec.Cfg.RunAsGroup != "section-group" {
		t.Errorf("a flag that was not given must not touch what the file settled, got %q", mcpxec.Cfg.RunAsGroup)
	}
	if mcpxec.Cfg.PIDFile != "/var/run/section.pid" {
		t.Errorf("the same for the pid file, got %q", mcpxec.Cfg.PIDFile)
	}
	if !mcpxec.Cfg.Daemon {
		t.Errorf("a switch that was not given must not touch what the file settled, got %v", mcpxec.Cfg.Daemon)
	}
}

func TestWritePIDFileWritesItsOwnID(t *testing.T) {
	configForTest(t)
	pidPath := pidfilePath(t)
	mcpxec.Cfg.PIDFile = pidPath

	if err := mcpxec.WritePIDFile(); err != nil {
		t.Fatalf("write the pid file: %v", err)
	}
	data, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read the pid file back: %v", err)
	}
	if got := strings.TrimSpace(string(data)); got != strconv.Itoa(os.Getpid()) {
		t.Errorf("the file must hold this process's own ID, got %q, the process is %d", got, os.Getpid())
	}

	// and it is taken back at shutdown, while it still holds that ID
	mcpxec.RemovePIDFile()
	if _, err := os.Stat(pidPath); err == nil {
		t.Errorf("the file this process wrote must be gone after the shutdown cleanup, still there: %s", pidPath)
	}
}

func TestEmptyPidfileWritesNothing(t *testing.T) {
	configForTest(t)
	dir := t.TempDir()
	mcpxec.Cfg.PIDFile = ""

	if err := mcpxec.WritePIDFile(); err != nil {
		t.Fatalf("an empty setting is not an error, got %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Errorf("nothing must have been written, got %d files in %s", len(entries), dir)
	}

	mcpxec.RemovePIDFile() // the same on the way out, and it must not touch the directory
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Errorf("an empty setting must leave the directory alone, got %d files", len(entries))
	}
}

func TestRemovePIDFileLeavesAnotherProcessesIDAlone(t *testing.T) {
	configForTest(t)
	path := pidfilePath(t)
	other := 999998 // no process here has this ID — the point is that the file is not ours
	if err := os.WriteFile(path, []byte(strconv.Itoa(other)+"\n"), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	mcpxec.Cfg.PIDFile = path

	mcpxec.RemovePIDFile()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the file must have been left alone: %v", err)
	}
	if got := strings.TrimSpace(string(data)); got != strconv.Itoa(other) {
		t.Errorf("the file must have been left alone, got %q", got)
	}
}

func TestWritePIDFileRefusesAPathItCannotWrite(t *testing.T) {
	configForTest(t)
	// a directory that is not there — the setting is refused, not dropped quietly, the
	// way the project refuses the settings it cannot honour
	mcpxec.Cfg.PIDFile = filepath.Join(t.TempDir(), "no-such-dir", "mcp-exec.pid")

	err := mcpxec.WritePIDFile()
	if err == nil {
		t.Fatal("a path the process cannot write to must stop the startup")
	}
	if !strings.Contains(err.Error(), "pidfile") {
		t.Errorf("the message must name the setting it refused, got %v", err)
	}
}

func TestRunStopsOnAPidfilePathItCannotWrite(t *testing.T) {
	configForTest(t)
	cliFlagsForTest(t, mcpxec.CommandLineFlags{})
	// stdio, so the test stops at the pid file itself: no log file is opened, no port is
	// bound, nothing listens — Run returns the reason before a request is served
	path := iniFile(t, "[server]\ntransport = stdio\npidfile = /no-such-dir-9f3c2a/mcp-exec.pid\n")

	err := mcpxec.Run("", path)
	if err == nil {
		t.Fatal("a pid file the process cannot write must stop the startup")
	}
	if !strings.Contains(err.Error(), "pidfile") {
		t.Errorf("the message must name the setting it refused, got %v", err)
	}
}
