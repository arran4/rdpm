package rdpm

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func agyUsageRuntime(agent string) (string, bool) {
	runtime, ok := strings.CutPrefix(agent, "AGY usage ")
	switch runtime {
	case "host", "podman", "docker":
		return runtime, ok
	default:
		return "", false
	}
}

func agyUsageStep(runtime string) (Step, error) {
	switch runtime {
	case "host":
		return Step{"agy", []string{"usage"}}, nil
	case "podman", "docker":
		return Step{"run-dev-" + runtime + ".sh", []string{"--ephemeral-container", "--no-workspace-mount", "--", "agy", "usage"}}, nil
	default:
		return Step{}, fmt.Errorf("choose host, podman or docker for AGY usage")
	}
}

// AGYUsage is a subcommand `rdpm agy-usage` -- Run Antigravity usage without launching a project.
// Use the selected runtime's existing authentication. In a container, select the
// existing project's named home by running from that directory or setting SANDBOX_NAME.
//
// Flags:
//
//	runtime: --runtime Execution location (host, podman or docker); defaults to podman
func AGYUsage(runtime string) error {
	if runtime == "" {
		runtime = "podman"
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	return executeAGYUsage(cwd, runtime)
}

func executeAGYUsage(projectPath, runtime string) error {
	step, err := agyUsageStep(runtime)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath(step.Bin); err != nil {
		return fmt.Errorf("AGY usage (%s): %w", runtime, err)
	}
	// The container launcher keys its existing named authentication volume
	// by project basename (or the caller's SANDBOX_NAME). Never mount that
	// project's workspace for a usage query. Host execution uses home only;
	// do not inspect credentials or invent a login-status probe.
	dir, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cmd := exec.Command(step.Bin, step.Args...)
	cmd.Dir = dir
	if runtime != "host" {
		sandbox := os.Getenv("SANDBOX_NAME")
		if sandbox == "" {
			sandbox = "rdpm-agy-usage"
			if projectPath != "" && filepath.Clean(projectPath) != filepath.Clean(dir) {
				sandbox = filepath.Base(projectPath)
			}
			cmd.Env = append(os.Environ(), "SANDBOX_NAME="+sandbox)
		}
	}
	fmt.Printf("\n$ %s\n", formatStep(step))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("AGY usage (%s): %w", runtime, err)
	}
	return nil
}
