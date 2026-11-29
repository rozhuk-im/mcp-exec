package mcpxec_test

import (
	"strings"
	"testing"

	mcpxec "github.com/mcp-exec/src"
)

// Tests for the two TLS settings: [server] tls_cert and tls_key, the keys the INI reader
// learned on the way to the prefix, and MCP_EXEC_TLS_CERT and MCP_EXEC_TLS_KEY as their
// env overrides. The bare TLS_CERT/TLS_KEY spelling the code read before the keys existed
// is not an override any more — the prefix is what makes a variable the server's own — so
// a test pins that down too. Run() is reached only through the certificate check it does
// before it binds anything, the way the pid-file test reaches the pid file.

func TestServerSectionReadsTLSCertAndKey(t *testing.T) {
	configForTest(t)
	t.Setenv("MCP_EXEC_TLS_CERT", "") // pin the env overrides so the assertions below hold
	t.Setenv("MCP_EXEC_TLS_KEY", "")
	path := iniFile(t, "[server]\ntransport = https\ntls_cert = /etc/mcp-exec/cert.pem\ntls_key = /etc/mcp-exec/key.pem\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.TLSCert != "/etc/mcp-exec/cert.pem" {
		t.Errorf("[server] tls_cert must reach the config, got %q", mcpxec.Cfg.TLSCert)
	}
	if mcpxec.Cfg.TLSKey != "/etc/mcp-exec/key.pem" {
		t.Errorf("[server] tls_key must reach the config, got %q", mcpxec.Cfg.TLSKey)
	}
	if mcpxec.Cfg.Transport != "https" {
		t.Errorf("the new keys must not confuse the reader, transport should stay https, got %q", mcpxec.Cfg.Transport)
	}
}

func TestEnvTLSCertAndKeyOverrideTheSection(t *testing.T) {
	configForTest(t)
	t.Setenv("MCP_EXEC_TLS_CERT", "/etc/mcp-exec/env-cert.pem")
	t.Setenv("MCP_EXEC_TLS_KEY", "/etc/mcp-exec/env-key.pem")
	path := iniFile(t, "[server]\ntls_cert = /etc/mcp-exec/section-cert.pem\ntls_key = /etc/mcp-exec/section-key.pem\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.TLSCert != "/etc/mcp-exec/env-cert.pem" {
		t.Errorf("MCP_EXEC_TLS_CERT beats the section, got %q", mcpxec.Cfg.TLSCert)
	}
	if mcpxec.Cfg.TLSKey != "/etc/mcp-exec/env-key.pem" {
		t.Errorf("MCP_EXEC_TLS_KEY beats the section, got %q", mcpxec.Cfg.TLSKey)
	}
}

func TestUnprefixedTLSVariablesAreNoLongerRead(t *testing.T) {
	configForTest(t)
	// the old spelling is only the old spelling now: the file settles these two, and an
	// empty key is what an empty environment leaves
	t.Setenv("TLS_CERT", "/etc/mcp-exec/old-cert.pem")
	t.Setenv("TLS_KEY", "/etc/mcp-exec/old-key.pem")
	t.Setenv("MCP_EXEC_TLS_CERT", "")
	t.Setenv("MCP_EXEC_TLS_KEY", "")
	path := iniFile(t, "[server]\nname = tls-keys\n")

	if err := mcpxec.LoadConfig(path); err != nil {
		t.Fatalf("load config: %v", err)
	}
	if mcpxec.Cfg.TLSCert != "" || mcpxec.Cfg.TLSKey != "" {
		t.Errorf("TLS_CERT/TLS_KEY alone must not set the two, got %q and %q", mcpxec.Cfg.TLSCert, mcpxec.Cfg.TLSKey)
	}
}

func TestRunStopsOnHTTPSWithoutCertificates(t *testing.T) {
	configForTest(t)
	cliFlagsForTest(t, mcpxec.CommandLineFlags{})
	t.Setenv("MCP_EXEC_TLS_CERT", "") // pin the env overrides — the file says nothing either
	t.Setenv("MCP_EXEC_TLS_KEY", "")
	// the transport stops at the certificate check before it binds anything, so the test
	// sees the same reason a real startup would see
	path := iniFile(t, "[server]\ntransport = https\n")

	err := mcpxec.Run("", path)
	if err == nil {
		t.Fatal("https without a certificate and a key must stop the startup")
	}
	if !strings.Contains(err.Error(), "tls_cert") {
		t.Errorf("the message must name the settings it refused, got %v", err)
	}
}
