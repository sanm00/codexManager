package cxm

import (
	"reflect"
	"strings"
	"testing"
)

func TestRunRejectsAuthCommands(t *testing.T) {
	for _, args := range [][]string{
		{"login"}, {"logout"}, {"login", "status"},
		{"-c", `model="placeholder"`, "logout"},
		{"--config", "model=x", "login", "--device-auth"},
		{"--config=model=x", "--no-alt-screen", "logout"},
		{"-cmodel=x", "-m", "exec", "login"},
		{"--profile", "mcp", "logout"},
		{"--search", "--cd", "project", "--model=x", "login"},
		{"--image", "exec", "--no-alt-screen", "logout"},
		{"-i", "file", "mcp", "--search", "login"},
		{"--future-option", "exec", "login"},
		{"prompt", "logout"},
	} {
		_, err := command("codex", "/test", "run", args)
		if err == nil || !strings.Contains(err.Error(), "cxm login") {
			t.Errorf("run %q: expected authentication error, got %v", args, err)
		}
	}
}

func TestRunPreservesNonAuthArguments(t *testing.T) {
	for _, args := range [][]string{
		{"--", "login"}, {"--model", "login"}, {"-p", "logout", "resume"}, {"-i", "login"},
		{"--config", "model=logout", "exec", "login"},
		{"--no-alt-screen", "mcp", "login", "server"},
		{"-mexample", "exec", "logout"}, {"explain login and logout"},
		{"resume", "login"}, {"help", "logout"},
	} {
		cmd, err := command("codex", "/test", "run", args)
		if err != nil || !reflect.DeepEqual(cmd.Args[3:], args) {
			t.Errorf("run %q: got %v, %v", args, cmd, err)
		}
	}
	for _, mode := range []string{"exec", "login", "logout"} {
		if _, err := command("codex", "/test", mode, []string{"login"}); err != nil {
			t.Errorf("%s: %v", mode, err)
		}
	}
}
