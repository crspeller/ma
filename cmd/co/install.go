package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

func newInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Install shell integration",
		Long: `Install shell integration for automatic directory changing.

This sets up a shell wrapper function that intercepts co commands
and automatically changes directory when needed.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          runInstall,
	}
}

func detectShell() string {
	shell := os.Getenv("SHELL")
	base := filepath.Base(shell)
	switch base {
	case "zsh":
		return "zsh"
	case "fish":
		return "fish"
	default:
		return "bash"
	}
}

func rcFilePath(shell string) string {
	home, _ := os.UserHomeDir()
	switch shell {
	case "zsh":
		return filepath.Join(home, ".zshrc")
	case "fish":
		return filepath.Join(home, ".config", "fish", "conf.d", "co.fish")
	default:
		return filepath.Join(home, ".bashrc")
	}
}

func appendToRCIfNeeded(rcPath, sourceLine string) error {
	content, err := os.ReadFile(rcPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read rc file: %w", err)
	}
	if strings.Contains(string(content), sourceLine) {
		return nil // already present
	}
	f, err := os.OpenFile(rcPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open rc file: %w", err)
	}
	defer f.Close()
	if len(content) > 0 && !strings.HasSuffix(string(content), "\n") {
		fmt.Fprintln(f)
	}
	fmt.Fprintln(f, sourceLine)
	return nil
}

func runInstall(cmd *cobra.Command, args []string) error {
	w := cmd.OutOrStdout()
	shell := detectShell()

	binaryPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("get executable path: %w", err)
	}

	// Resolve symlinks
	binaryPath, err = filepath.EvalSymlinks(binaryPath)
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("get home directory: %w", err)
	}

	var wrapper string
	var initFilePath string

	switch shell {
	case "fish":
		wrapper = FishWrapper(binaryPath)
		initFilePath = filepath.Join(home, ".config", "fish", "conf.d", "co.fish")
	case "zsh":
		wrapper = BashZshWrapper(binaryPath)
		initFilePath = filepath.Join(home, ".co", "co.zsh")
	default: // bash
		wrapper = BashZshWrapper(binaryPath)
		initFilePath = filepath.Join(home, ".co", "co.bash")
	}

	// Create parent directory
	if err := os.MkdirAll(filepath.Dir(initFilePath), 0755); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	// Write init file
	if err := os.WriteFile(initFilePath, []byte(wrapper+"\n"), 0644); err != nil {
		return fmt.Errorf("write init file: %w", err)
	}

	fmt.Fprintf(w, "Wrote shell integration to %s\n", initFilePath)

	// For bash/zsh, add source line to rc file
	if shell != "fish" {
		rcPath := rcFilePath(shell)
		sourceLine := fmt.Sprintf("source %s", initFilePath)
		if err := appendToRCIfNeeded(rcPath, sourceLine); err != nil {
			return fmt.Errorf("update rc file: %w", err)
		}
		fmt.Fprintf(w, "Added source line to %s\n", rcPath)
	}

	fmt.Fprintf(w, "\nShell integration installed for %s.\n", shell)
	fmt.Fprintln(w, "Restart your shell or run: source", initFilePath)

	return nil
}
