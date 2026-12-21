package cxm

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

func childEnv(environ []string, home string) []string {
	excluded := map[string]bool{
		"CXM_EVENT_FD": true, "CXM_TASK_ID": true, "CXM_DEV_HOME": true, "CODEX_HOME": true,
		"OPENAI_API_KEY": true, "CODEX_API_KEY": true, "CODEX_ACCESS_TOKEN": true,
		"OPENAI_IDENTITY_TOKEN_FILE": true, "OPENAI_IDENTITY_PROVIDER_ID": true,
	}
	out := make([]string, 0, len(environ)+1)
	for _, v := range environ {
		k, _, _ := strings.Cut(v, "=")
		if !excluded[k] {
			out = append(out, v)
		}
	}
	return append(out, "CODEX_HOME="+home)
}

// Codex can recognize a root auth command even after a positional prompt.
// Only stop looking when we know the remaining words belong to a subcommand
// or follow Codex's own "--". Unknown options can take subcommand names as
// values, so don't infer a subcommand boundary after one.
func hasAuthCommand(args []string) bool {
	ambiguous := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--":
			return false
		case "login", "logout":
			return true
		case "-c", "--config", "-m", "--model", "-p", "--profile", "-s", "--sandbox",
			"-C", "--cd", "-a", "--ask-for-approval", "--add-dir", "--enable", "--disable",
			"--remote", "--remote-auth-token-env", "--env", "--local-provider":
			i++
		case "-i", "--image":
			// At least one filename is required. Extra filenames can look
			// like subcommands, so don't use them to end this check.
			i++
			ambiguous = true
		case "--strict-config", "--cloud", "--oss", "--approve-for-me", "--worktree",
			"--dangerously-bypass-approvals-and-sandbox", "--dangerously-bypass-hook-trust",
			"--search", "--no-alt-screen", "--no-daemon", "--full-auto":
			continue
		case "exec", "e", "review", "resume", "fork", "mcp", "help", "sandbox", "debug",
			"app", "app-server", "agents", "plugin", "remote-control", "completion", "update",
			"doctor", "queue", "archive", "delete", "unarchive", "features", "exec-server":
			if !ambiguous {
				return false
			}
		default:
			if !strings.HasPrefix(arg, "-") || strings.Contains(arg, "=") {
				continue
			}
			// Short options with attached values, e.g. -mexample.
			if len(arg) > 2 && strings.IndexByte("cmpsCa", arg[1]) >= 0 {
				continue
			}
			ambiguous = true
		}
	}
	return false
}

func command(binary, home, mode string, args []string) (*exec.Cmd, error) {
	if mode == "run" && hasAuthCommand(args) {
		return nil, errors.New("The run command cannot sign you in or out.\nUse cxm login NAME or cxm logout NAME.")
	}
	// Managed profiles use file-based ChatGPT credentials; do not allow a
	// conflicting auth store override through the wrapper.
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		var assignment string
		switch {
		case arg == "-c" || arg == "--config":
			if i+1 < len(args) {
				i++
				assignment = args[i]
			}
		case strings.HasPrefix(arg, "--config="):
			assignment = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-c") && !strings.HasPrefix(arg, "--"):
			assignment = strings.TrimPrefix(strings.TrimPrefix(arg, "-c"), "=")
		}
		key, _, _ := strings.Cut(assignment, "=")
		if strings.Trim(strings.TrimSpace(key), "\"'") == "cli_auth_credentials_store" {
			return nil, errors.New("cxm manages credential storage for each account.\nRemove the cli_auth_credentials_store override and try again.")
		}
	}
	all := []string{"-c", `cli_auth_credentials_store="file"`}
	if mode != "run" {
		all = append(all, mode)
	}
	all = append(all, args...)
	cmd := exec.Command(binary, all...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = childEnv(os.Environ(), home)
	return cmd, nil
}
