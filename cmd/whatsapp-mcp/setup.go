package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/lwlee2608/whatsapp-mcp/internal/setup"
)

const serverName = "whatsapp"

func runSetup(args []string) {
	flags := flag.NewFlagSet("setup", flag.ExitOnError)
	noRegister := flags.Bool("no-register", false, "do not register the server with Claude Code")
	_ = flags.Parse(args)

	run("", setup.Run)
	if *noRegister {
		fmt.Println("Done.")
		return
	}
	if err := register(); err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		os.Exit(1)
	}
	fmt.Println("Done. Restart Claude Code, then run /mcp to check.")
}

func register() error {
	claude, err := exec.LookPath("claude")
	if err != nil {
		fmt.Println("! claude CLI not found; register manually:")
		fmt.Printf("  claude mcp add -s user %s -- whatsapp-mcp\n", serverName)
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.Contains(exe, string(filepath.Separator)+"go-build") || strings.HasPrefix(exe, os.TempDir()) {
		fmt.Println("! Not registered: this is a temporary `go run` binary; run setup from an installed binary")
		return nil
	}

	if out, err := exec.Command(claude, "mcp", "get", serverName).Output(); err == nil {
		reg := parseRegistration(string(out))
		if reg.userScope && sameBinary(reg.command, exe) {
			fmt.Printf("✓ Already registered with Claude Code as %q\n", serverName)
			return nil
		}
		fmt.Printf("! %q is already registered with another command or scope (command: %s)\n", serverName, reg.command)
		fmt.Printf("  To replace it, run: %s, then run whatsapp-mcp setup again\n", reg.remove)
		return nil
	}

	if out, err := exec.Command(claude, "mcp", "add", "-s", "user", serverName, "--", exe).CombinedOutput(); err != nil {
		return fmt.Errorf("claude mcp add: %v: %s", err, strings.TrimSpace(string(out)))
	}
	fmt.Printf("✓ Registered with Claude Code as %q (user scope)\n", serverName)
	return nil
}

type registration struct {
	command   string
	userScope bool
	remove    string
}

func parseRegistration(out string) registration {
	reg := registration{remove: "claude mcp remove " + serverName}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Command:"):
			reg.command = strings.TrimSpace(strings.TrimPrefix(line, "Command:"))
		case strings.HasPrefix(line, "Scope:"):
			reg.userScope = strings.Contains(line, "User config")
		case strings.Contains(line, "claude mcp remove"):
			reg.remove = line[strings.Index(line, "claude mcp remove"):]
		}
	}
	return reg
}

func sameBinary(command, exe string) bool {
	path, err := exec.LookPath(command)
	if err != nil {
		return false
	}
	a, errA := filepath.EvalSymlinks(path)
	b, errB := filepath.EvalSymlinks(exe)
	return errA == nil && errB == nil && a == b
}
