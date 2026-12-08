package mcpxec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// This file implements the two command tools of this server: exec runs a program
// directly with arguments, shell hands the command line to a shell interpreter. They
// share everything the run itself needs — the report renderer, the working directory and
// process-group settings, the run-or-timeout wait — so the two of them live in one
// file, the way tool_edit_file.go holds the file tool. Both tools are RCE by
// design: what the caller names is what runs, and no roots confine them, which is
// the documented "trusted caller" model this server runs on. Pure stdlib, like the
// rest of the project.

// ExecParams represents parameters for exec tool
type ExecParams struct {
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Env     []string `json:"env,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Timeout int      `json:"timeout,omitempty"`
}

// ShellParams represents parameters for shell tool
type ShellParams struct {
	Command string   `json:"command"`
	Shell   string   `json:"shell"`
	Env     []string `json:"env"`
	Dir     string   `json:"dir"`
	Timeout int      `json:"timeout"`
}

// execTool and shellTool are the tool definitions, worded the way the standard tools
// are worded; they mirror editFileTool() in tool_edit_file.go, so every tool the
// server defines is a function of its own. The key is the [tool:<name>] section name, the
// argument ToolName builds the announced name from, and the title the tool reports.
func execTool() Tool {
	key := "exec"
	return Tool{
		Name:        ToolName(key),
		Title:       key,
		Description: fmt.Sprintf("Execute a program directly with arguments, on %s", ServerName()),
		InputSchema: InputSchema{
			Type: "object",
			Properties: map[string]any{
				"command": map[string]any{
					"type":        "string",
					"description": "Program to execute",
				},
				"args": map[string]any{
					"type":        "array",
					"description": "Program arguments",
					"items":       map[string]any{"type": "string"},
				},
				"env": map[string]any{
					"type":        "array",
					"description": "Environment variables as KEY=VALUE pairs",
					"items":       map[string]any{"type": "string"},
				},
				"dir": map[string]any{
					"type":        "string",
					"description": "Working directory for the command",
				},
				"timeout": map[string]any{
					"type":        "integer",
					"description": "Timeout in seconds",
				},
			},
			Required: []string{"command"},
		},
		Annotations: toolHints(false, true, false, true),
	}
}

func shellTool() Tool {
	key := "shell" // the [tool:shell] name, the argument of ToolName, the title
	return Tool{
		Name:        ToolName(key),
		Title:       key,
		Description: fmt.Sprintf("Execute a command through shell interpreter, on %s", ServerName()),
		InputSchema: InputSchema{
			Type: "object",
			Properties: map[string]any{
				"command": map[string]any{
					"type":        "string",
					"description": "Shell command to execute",
				},
				"shell": map[string]any{
					"type":        "string",
					"description": "Shell to use (default: /bin/sh)",
				},
				"env": map[string]any{
					"type":        "array",
					"description": "Environment variables",
					"items":       map[string]any{"type": "string"},
				},
				"dir": map[string]any{
					"type":        "string",
					"description": "Working directory",
				},
				"timeout": map[string]any{
					"type":        "integer",
					"description": "Timeout in seconds",
				},
			},
			Required: []string{"command"},
		},
		Annotations: toolHints(false, true, false, true),
	}
}

func executeCommand(params json.RawMessage) (string, error) {
	var p ExecParams
	if err := json.Unmarshal(params, &p); err != nil {
		return "", fmt.Errorf("invalid parameters: %w", err)
	}

	if p.Command == "" {
		return "", errors.New("command is required")
	}

	// Build command
	cmd := exec.Command(p.Command, p.Args...)

	// Set environment
	if len(p.Env) > 0 {
		cmd.Env = p.Env
	} else {
		cmd.Env = os.Environ()
	}

	// Setup output buffers — stdout and stderr are always captured, whatever
	// the exit code turns out to be, so both are always reportable
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	// Working directory, chroot, process group
	applyProcSettings(cmd, p.Dir)

	return runWithTimeout(cmd, "exec", p.Command, p.Timeout, &stdoutBuf, &stderrBuf)
}

func executeShell(params json.RawMessage) (string, error) {
	var p ShellParams
	if err := json.Unmarshal(params, &p); err != nil {
		return "", fmt.Errorf("invalid parameters: %w", err)
	}

	if p.Command == "" {
		return "", errors.New("command is required")
	}

	if p.Shell == "" {
		p.Shell = "/bin/sh"
	}

	cmd := exec.Command(p.Shell, "-c", p.Command)

	// Set environment
	if len(p.Env) > 0 {
		cmd.Env = p.Env
	} else {
		cmd.Env = os.Environ()
	}

	// Setup output buffers — stdout and stderr are always captured, whatever
	// the exit code turns out to be, so both are always reportable
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	// Working directory, chroot, process group
	applyProcSettings(cmd, p.Dir)

	return runWithTimeout(cmd, "shell", p.Command, p.Timeout, &stdoutBuf, &stderrBuf)
}

// ResolveDir computes the working directory, guarding against path traversal.
// With chroot the path is resolved INSIDE the new root (Go performs chroot()
// in the child before applying cmd.Dir). Without chroot the path is a host path.
func ResolveDir(dir string) string {
	if dir == "" {
		return ""
	}
	// Prefixing with "/" makes Clean collapse ".." without escaping the root
	clean := filepath.Clean("/" + dir)
	if Cfg.ChrootPath != "" {
		return clean
	}
	return dir
}

func applyProcSettings(cmd *exec.Cmd, dir string) {
	if dir != "" {
		cmd.Dir = ResolveDir(dir)
	}
	// Setpgid lets us kill the whole process group on timeout
	cmd.SysProcAttr = ProcAttr(Cfg.ChrootPath, true)
}

// runWithTimeout runs the command and waits for completion or timeout. A command
// that ran is reported whatever its exit code was; a command that could not be
// started (program not found, missing path/working directory) comes back as an error.
// key is the tool the run belongs to — its own [tool:<name>] section decides how the
// answer is spelled (see reportText).
func runWithTimeout(cmd *exec.Cmd, key, executed string, timeoutSec int, stdoutBuf, stderrBuf *bytes.Buffer) (string, error) {
	var timeout time.Duration
	if timeoutSec > 0 {
		timeout = time.Duration(timeoutSec) * time.Second
	} else {
		timeout = 60 * time.Second
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Run()
	}()

	select {
	case err := <-done:
		// stdout/stderr are reported whatever the exit code was — a successful
		// run that wrote to stderr is not an error, and stderr must not be lost
		exitCode := 0
		if cmd.ProcessState != nil {
			exitCode = cmd.ProcessState.ExitCode()
		}
		if err != nil {
			var exitErr *exec.ExitError
			// Non-zero exit code is a normal outcome — it is reported as the usual
			// process report. Anything else is a real failure: the program is not in
			// $PATH, the given path does not exist, the working directory is missing,
			// the process never started. Such an error is logged AND returned — a
			// failure that stops at the log never reaches the client, which would
			// otherwise read an empty "exit code 0" report for a run that happened
			// nowhere (the caller sees it as the JSON-RPC error -32000 in handleToolsCall)
			if !errors.As(err, &exitErr) {
				logPrintf("exec error for %q: %v", executed, err)
				return "", err
			}
		}
		return reportText(key, executed, exitCode, stdoutBuf.String(), stderrBuf.String(), ""), nil
	case <-time.After(timeout):
		if cmd.Process != nil {
			if kerr := KillChild(cmd); kerr != nil {
				logPrintf("kill error for %q: %v", executed, kerr)
			}
		}
		// Give the child a moment to die so buffers are complete before we read them
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		return reportText(key, executed, -1, stdoutBuf.String(), stderrBuf.String(),
			fmt.Sprintf("Timed out: killed after %d seconds", int(timeout.Seconds()))), nil
	}
}

// reportText is the answer of the two command tools, spelled in the file that owns
// them: the exit code, then stdout, then stderr. The command line they belong to goes
// on top of it only while the tool's [tool:<name>] echo is on — with it off the answer
// is the results only. The STDERR section is always there, so a caller can tell
// "nothing on stderr" from "stderr was dropped", and a run the timeout cut short says
// so whatever echo says.
func reportText(key, executed string, exitCode int, stdout, stderr, note string) string {
	var sb strings.Builder
	if ToolEcho(key) {
		sb.WriteString("Command executed: " + executed + "\n")
	}
	sb.WriteString(fmt.Sprintf("Exit code: %d\n", exitCode))
	if note != "" {
		sb.WriteString(note + "\n")
	}
	if stdout != "" {
		sb.WriteString(fmt.Sprintf("\n--- STDOUT ---\n%s", stdout))
	}
	sb.WriteString(fmt.Sprintf("\n--- STDERR ---\n%s", stderr))
	return sb.String()
}
