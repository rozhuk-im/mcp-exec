package mcpxec_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	mcpxec "github.com/mcp-exec/src"
)

// Tests for the per-tool sections — [tool:<name>], one section per tool, the tool named
// by its plain name. The enable key is the switch: a tool that is switched off is not
// announced through tools/list, and a direct tools/call does not reach its handler
// either; a tool no section names keeps the default (enabled). The echo key belongs to
// the two command tools — with it off the report is the results only. A tool no section
// names keeps that default too (echo on).

// configForTest pins the process-wide config for one test and restores it
// afterwards (the tests share the global Cfg), so a test may replace the Tools
// map or run LoadConfig without leaking into its neighbours.
func configForTest(t *testing.T) {
	t.Helper()
	old := mcpxec.Cfg
	t.Cleanup(func() { mcpxec.Cfg = old })
}

// iniFile writes a configuration file into the test's own directory and returns
// its path — the path the --config flag would take.
func iniFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tools.ini")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// callTool runs a tools/call round trip for a named tool through the exported API,
// the same path an MCP client takes — toolName is the plain name the section is named
// for, and the request carries it the way the server announces it.
func callTool(t *testing.T, toolName, args string) *mcpxec.MCPResponse {
	t.Helper()
	req := &mcpxec.MCPRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/call",
		Params:  json.RawMessage(`{"name": "` + mcpxec.ToolName(toolName) + `", "arguments": ` + args + `}`),
	}
	return mcpxec.HandleRequest(req)
}

// toolNames pulls the announced names out of a tools/list answer, in order.
func toolNames(t *testing.T, resp *mcpxec.MCPResponse) []string {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("expected a tools/list result, got a JSON-RPC error: %v", resp.Error)
	}
	result, ok := resp.Result.(mcpxec.ListToolsResponse)
	if !ok {
		t.Fatalf("expected ListToolsResponse, got %T", resp.Result)
	}
	var names []string
	for _, tool := range result.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func TestToolSectionsParseKeys(t *testing.T) {
	configForTest(t)
	t.Setenv("MCP_EXEC_PORT", "") // pin the env override so the assertions below hold
	t.Setenv("MCP_EXEC_DISABLED_TOOLS", "")
	path := iniFile(t, "[server]\nport = 9999\n\n[tool:exec]\nenable = off\n\n[tool:shell]\nenable = yes\n\n[tool:edit_file]\nenable = true\necho = off\n\n[tool:mystery_tool]\nenable = off\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.Port != 9999 {
		t.Errorf("a per-tool section must not confuse the reader, port should stay 9999, got %d", mcpxec.Cfg.Port)
	}
	if mcpxec.ToolEnabled("exec") {
		t.Error("enable = off must switch the tool off")
	}
	if !mcpxec.ToolEnabled("shell") {
		t.Error("enable = yes must switch the tool on")
	}
	if !mcpxec.ToolEnabled("edit_file") {
		t.Error("enable = true must keep the tool on")
	}
	if !mcpxec.ToolEnabled("unmentioned_tool") {
		t.Error("a tool no section names keeps the default (enabled)")
	}
	if mcpxec.ToolEnabled("mystery_tool") {
		t.Error("enable = false must be recorded even for a tool that does not exist")
	}
	// a section writing one key leaves the other one at its default
	if !mcpxec.ToolEcho("exec") {
		t.Error("a section that did not write echo keeps the default (on)")
	}
	if mcpxec.ToolEcho("edit_file") {
		t.Error("echo = off must be recorded")
	}
	if !mcpxec.ToolEcho("mystery_tool") {
		t.Error("a section that wrote only enable keeps the echo default (on)")
	}
}

func TestToolSectionWritesOneKeyOnly(t *testing.T) {
	// the same rule from the other side: the key the section does not write keeps the
	// default, whatever that key is
	configForTest(t)
	path := iniFile(t, "[tool:shell]\necho = off\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if !mcpxec.ToolEnabled("shell") {
		t.Error("a section that did not write enable keeps the default (on)")
	}
	if mcpxec.ToolEcho("shell") {
		t.Error("echo = off must switch the echo off")
	}
}

func TestToolsListSkipsDisabledTool(t *testing.T) {
	configForTest(t)
	mcpxec.Cfg.Tools = map[string]mcpxec.ToolSettings{"shell": {Enable: false, Echo: true}}

	resp := mcpxec.HandleRequest(&mcpxec.MCPRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"})
	names := strings.Join(toolNames(t, resp), ",")
	if want := strings.Join([]string{mcpxec.ToolName("exec"), mcpxec.ToolName("edit_file")}, ","); names != want {
		t.Errorf("a disabled tool must not be announced, expected %s, got %q", want, names)
	}
}

func TestToolsListEmptyWhenAllToolsOff(t *testing.T) {
	configForTest(t)
	mcpxec.Cfg.Tools = map[string]mcpxec.ToolSettings{"exec": {Enable: false, Echo: true}, "shell": {Enable: false, Echo: true}, "edit_file": {Enable: false, Echo: true}}

	resp := mcpxec.HandleRequest(&mcpxec.MCPRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"})
	if len(toolNames(t, resp)) != 0 {
		t.Errorf("every switched-off tool must stay out of the list, got %v", toolNames(t, resp))
	}

	// and the empty list marshals as [], not null — that is what the client sees
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"tools":[]`) {
		t.Errorf("the empty announcement must marshal as an empty list, got %s", b)
	}
}

func TestDisabledToolCallIsRefused(t *testing.T) {
	configForTest(t)
	mcpxec.Cfg.Tools = map[string]mcpxec.ToolSettings{"exec": {Enable: false, Echo: true}}

	// the handler must not run: touch would have created the marker file
	marker := filepath.Join(t.TempDir(), "must_not_exist")
	// the path goes into the JSON in the slash form the rest of the suite uses — a
	// native Windows path would put raw backslashes into a JSON string, and JSON
	// would read them as escape sequences
	resp := callTool(t, "exec", `{"command":"touch","args":["`+filepath.ToSlash(marker)+`"]}`)

	if resp.Error == nil {
		t.Fatalf("a disabled tool must be refused, got result %#v", resp.Result)
	}
	if resp.Error.Code != -32602 {
		t.Errorf("a disabled tool is refused the way an unknown tool is, code -32602, got %d", resp.Error.Code)
	}
	if resp.Error.Message != "Invalid params" {
		t.Errorf("expected the message \"Invalid params\", got %q", resp.Error.Message)
	}
	if data, ok := resp.Error.Data.(string); !ok || !strings.Contains(data, "exec") {
		t.Errorf("data must name the refused tool, got %#v", resp.Error.Data)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the handler must not run for a disabled tool")
	}
}

func TestEnvDisabledToolsOverrideTheSections(t *testing.T) {
	configForTest(t)
	t.Setenv("MCP_EXEC_DISABLED_TOOLS", "shell,edit_file")
	path := iniFile(t, "[tool:shell]\nenable = true\n\n[tool:exec]\nenable = false\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.ToolEnabled("shell") {
		t.Error("the env override must beat the section: shell must be off")
	}
	if mcpxec.ToolEnabled("edit_file") {
		t.Error("a tool named only by the env override must be off")
	}
	if mcpxec.ToolEnabled("exec") {
		t.Error("a tool the section switched off stays off")
	}
	// and the tool the env switched off keeps the echo default it never wrote
	if !mcpxec.ToolEcho("edit_file") {
		t.Error("the env override says nothing about echo, the default must hold")
	}
}

func TestDisabledToolNeighboursStayReachable(t *testing.T) {
	configForTest(t)
	mcpxec.Cfg.Tools = map[string]mcpxec.ToolSettings{"exec": {Enable: false, Echo: true}}

	// the positive control: only the switched-off tool is affected
	names := strings.Join(toolNames(t, mcpxec.HandleRequest(&mcpxec.MCPRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"})), ",")
	if want := strings.Join([]string{mcpxec.ToolName("shell"), mcpxec.ToolName("edit_file")}, ","); names != want {
		t.Errorf("the neighbours of a disabled tool must stay announced, expected %s, got %q", want, names)
	}

	// the shell tool answers through its documented default, /bin/sh, which is not
	// everywhere — the announcement above is what is checked on every platform
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("/bin/sh is not available on this platform")
	}

	resp := callTool(t, "shell", `{"command":"echo reachable","timeout":30}`)
	if resp.Error != nil {
		t.Fatalf("the enabled neighbour must answer the usual way, got JSON-RPC error %v", resp.Error)
	}
	if text := resultText(t, resp); !strings.Contains(text, "reachable") {
		t.Errorf("the enabled neighbour must still run its command, got %q", text)
	}
}

func TestEchoOnPutsTheCommandLineOnTop(t *testing.T) {
	// the default: the report starts with the command line the tool ran
	configForTest(t)
	mcpxec.Cfg.Tools = map[string]mcpxec.ToolSettings{"shell": {Enable: true, Echo: true}}
	needShell(t)

	resp := callTool(t, "shell", `{"command":"echo out; echo warn >&2","timeout":30}`)
	if resp.Error != nil {
		t.Fatalf("the tool must answer, got JSON-RPC error %v", resp.Error)
	}

	text := resultText(t, resp)
	if !strings.HasPrefix(text, "Command executed: echo out; echo warn >&2\n") {
		t.Errorf("echo on puts the command line first, got %q", text)
	}
	if !strings.Contains(text, "Exit code: 0") || !strings.Contains(text, "warn") {
		t.Errorf("the results must be reported too, got %q", text)
	}
}

func TestEchoOffReturnsResultsOnly(t *testing.T) {
	// echo off: the answer is the exit code, stdout and stderr — what was passed for
	// the run is not put back into it
	configForTest(t)
	mcpxec.Cfg.Tools = map[string]mcpxec.ToolSettings{"shell": {Enable: true, Echo: false}}
	needShell(t)

	resp := callTool(t, "shell", `{"command":"echo out; echo warn >&2","timeout":30}`)
	if resp.Error != nil {
		t.Fatalf("the tool must answer, got JSON-RPC error %v", resp.Error)
	}

	text := resultText(t, resp)
	if strings.Contains(text, "Command executed") {
		t.Errorf("echo off must keep the command line out of the answer, got %q", text)
	}
	if !strings.HasPrefix(text, "Exit code: 0\n") {
		t.Errorf("the answer must start with the results, got %q", text)
	}
	if !strings.Contains(text, "--- STDOUT ---\nout\n") || !strings.Contains(text, "--- STDERR ---\nwarn\n") {
		t.Errorf("both outputs must be reported, got %q", text)
	}
}

func TestEchoOffStillNamesTheTimeout(t *testing.T) {
	// the timeout marker is the one thing the command line used to carry, so it has to
	// survive the echo being off — otherwise a killed run reads like a plain exit
	configForTest(t)
	mcpxec.Cfg.Tools = map[string]mcpxec.ToolSettings{"shell": {Enable: true, Echo: false}}
	needShell(t)

	resp := callTool(t, "shell", `{"command":"sleep 5","timeout":1}`)
	if resp.Error != nil {
		t.Fatalf("a timeout is a result, not a JSON-RPC error, got %v", resp.Error)
	}

	text := resultText(t, resp)
	if strings.Contains(text, "Command executed") {
		t.Errorf("echo off must keep the command line out of the answer, got %q", text)
	}
	if !strings.Contains(text, "Exit code: -1") {
		t.Errorf("a killed run is reported with exit code -1, got %q", text)
	}
	if !strings.Contains(text, "Timed out") {
		t.Errorf("the answer must say the run was cut short, got %q", text)
	}
}

// needShell skips the test when this platform has no /bin/sh — the shell tool's
// documented default, which the tests below run their commands through.
func needShell(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("/bin/sh is not available on this platform")
	}
}
