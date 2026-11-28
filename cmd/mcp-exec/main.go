package main

import (
	"flag"
	"fmt"
	"os"

	mcpxec "github.com/mcp-exec/src"
)

// version is stamped by -ldflags at build time (-X main.version=...)
var version = "1.0.0"

func main() {
	// Command line flags take precedence over env vars and the config file
	configPath := flag.String("config", "", "Path to INI configuration file")
	showVersion := flag.Bool("version", false, "Print version and exit")
	runAsUser := flag.String("user", "", "User to drop to before serving — a name from the system database or a numeric ID (unix platforms)")
	runAsGroup := flag.String("group", "", "Group to drop to before serving — a name from the system database or a numeric ID (unix platforms)")
	pidFile := flag.String("pidfile", "", "Write the process ID to this file (empty = no pid file)")
	runAsDaemon := flag.Bool("daemon", false, "Run as daemon — re-exec + setsid (true/false)")
	flag.Parse()

	if *showVersion {
		fmt.Println("mcp-exec", version)
		return
	}

	// what the flags carried, for the library — LoadConfig applies them last, over the
	// env and the config file; a flag that was not given says nothing, and for a switch
	// "not given" is not the same as "false", so only a written one is handed over
	mcpxec.CliFlags = mcpxec.CommandLineFlags{
		User:    *runAsUser,
		Group:   *runAsGroup,
		PIDFile: *pidFile,
	}
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "daemon" {
			mcpxec.CliFlags.Daemon = runAsDaemon
		}
	})

	if err := mcpxec.Run(version, *configPath); err != nil {
		fmt.Fprintln(os.Stderr, "mcp-exec:", err)
		os.Exit(1)
	}
}
