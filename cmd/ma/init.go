package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/christopher/co/config"
	"github.com/christopher/co/sandbox"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type initOptions struct {
	JIRAEmail   string
	JIRAToken   string
	JIRABaseURL string
	Project     string
	Image       string
	SkipDocker  bool
}

type stepResult struct {
	Name    string
	Status  string // "ok", "warn", "fail", "skip"
	Message string
}

func newInitCmd(_ *App) *cobra.Command {
	var opts initOptions

	cmd := &cobra.Command{
		Use:     "init",
		Short:   "Set up ma for first use",
		GroupID: "setup",
		Long: `First-time setup for ma.

Configures JIRA credentials, verifies prerequisites (GitHub CLI, Docker),
and pulls the sandbox image.`,
		Example: `  ma init --jira-email dev@example.com --jira-token <token>
  ma init --skip-docker`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.JIRAEmail == "" {
				opts.JIRAEmail = os.Getenv("JIRA_USERNAME")
			}
			if opts.JIRAToken == "" {
				opts.JIRAToken = os.Getenv("JIRA_API_TOKEN")
			}
			if !cmd.Flags().Changed("jira-url") {
				if v := os.Getenv("JIRA_URL"); v != "" {
					opts.JIRABaseURL = v
				}
			}
			return runInit(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.JIRAEmail, "jira-email", "", "JIRA account email")
	cmd.Flags().StringVar(&opts.JIRAToken, "jira-token", "", "JIRA API token")
	cmd.Flags().StringVar(&opts.JIRABaseURL, "jira-url", "https://mattermost.atlassian.net", "JIRA base URL")
	cmd.Flags().StringVar(&opts.Project, "project", "", "project template to set up (e.g. MM, PLG)")
	cmd.Flags().StringVar(&opts.Image, "image", "", "sandbox image to pull")
	cmd.Flags().BoolVar(&opts.SkipDocker, "skip-docker", false, "skip Docker checks")

	return cmd
}

func runInit(ctx context.Context, opts initOptions) error {
	var results []stepResult

	// Step 1: Write config file
	r := stepWriteConfig(opts)
	results = append(results, r)
	printStep(r)
	if r.Status == "fail" {
		return printSummary(results)
	}

	// Step 2: Verify JIRA credentials
	r = stepVerifyJIRA(ctx, opts)
	results = append(results, r)
	printStep(r)

	// Step 3: GitHub CLI auth
	r = stepCheckGitHubAuth(ctx)
	results = append(results, r)
	printStep(r)

	// Step 4: Docker availability
	if opts.SkipDocker {
		r = stepResult{Name: "Docker", Status: "skip", Message: "skipped by --skip-docker"}
	} else {
		r = stepCheckDocker(ctx)
	}
	results = append(results, r)
	printStep(r)

	// Step 5: Pull sandbox image
	if !opts.SkipDocker && r.Status != "fail" {
		r = stepPullImage(ctx, opts.Image)
		results = append(results, r)
		printStep(r)
	}

	return printSummary(results)
}

func stepWriteConfig(opts initOptions) stepResult {
	if opts.JIRAEmail == "" || opts.JIRAToken == "" {
		return stepResult{
			Name:    "Config",
			Status:  "warn",
			Message: "no JIRA credentials provided; set --jira-email and --jira-token or edit ~/.config/ma/config.yaml",
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return stepResult{Name: "Config", Status: "fail", Message: err.Error()}
	}
	configPath := filepath.Join(home, ".config", "ma", "config.yaml")

	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		return stepResult{Name: "Config", Status: "fail", Message: err.Error()}
	}

	// Load existing config to preserve settings like sandbox.image.
	cfg, _ := config.LoadFrom(configPath)
	if cfg == nil {
		cfg = &config.Config{}
	}

	cfg.JIRAEmail = opts.JIRAEmail
	cfg.JIRAAPIToken = opts.JIRAToken
	cfg.JIRABaseURL = opts.JIRABaseURL
	if cfg.Agent == "" {
		cfg.Agent = "claude-code"
	}

	data, _ := yaml.Marshal(cfg)
	if err := os.WriteFile(configPath, data, 0600); err != nil {
		return stepResult{Name: "Config", Status: "fail", Message: err.Error()}
	}

	return stepResult{Name: "Config", Status: "ok", Message: configPath}
}

func stepVerifyJIRA(ctx context.Context, opts initOptions) stepResult {
	if opts.JIRAEmail == "" || opts.JIRAToken == "" {
		return stepResult{Name: "JIRA Auth", Status: "skip", Message: "no credentials to verify"}
	}

	creds := opts.JIRAEmail + ":" + opts.JIRAToken
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(creds))

	req, err := http.NewRequestWithContext(ctx, "GET", opts.JIRABaseURL+"/rest/api/3/myself", nil)
	if err != nil {
		return stepResult{Name: "JIRA Auth", Status: "warn", Message: "could not build request: " + err.Error()}
	}
	req.Header.Set("Authorization", auth)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return stepResult{Name: "JIRA Auth", Status: "warn", Message: "could not reach JIRA: " + err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 {
		return stepResult{Name: "JIRA Auth", Status: "ok", Message: "authenticated"}
	}
	return stepResult{Name: "JIRA Auth", Status: "warn", Message: fmt.Sprintf("JIRA returned %d; check credentials", resp.StatusCode)}
}

func stepCheckGitHubAuth(ctx context.Context) stepResult {
	cmd := exec.CommandContext(ctx, "gh", "auth", "status")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return stepResult{Name: "GitHub CLI", Status: "warn", Message: "not authenticated; run 'gh auth login'"}
	}
	return stepResult{Name: "GitHub CLI", Status: "ok", Message: "authenticated"}
}

func stepCheckDocker(ctx context.Context) stepResult {
	cmd := exec.CommandContext(ctx, "docker", "info")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return stepResult{Name: "Docker", Status: "fail", Message: "Docker not available; install and start Docker"}
	}
	return stepResult{Name: "Docker", Status: "ok", Message: "available"}
}

func stepPullImage(ctx context.Context, image string) stepResult {
	if image == "" {
		image = sandbox.DefaultImage
	}
	c := &sandbox.Container{Image: image}
	if err := c.Ensure(ctx); err != nil {
		return stepResult{
			Name:    "Sandbox Image",
			Status:  "warn",
			Message: fmt.Sprintf("pull failed: %v; to build locally run: ./build-sandbox.sh", err),
		}
	}
	return stepResult{Name: "Sandbox Image", Status: "ok", Message: image}
}

func printStep(r stepResult) {
	icon := map[string]string{
		"ok":   " OK ",
		"warn": "WARN",
		"fail": "FAIL",
		"skip": "SKIP",
	}[r.Status]
	fmt.Fprintf(os.Stderr, "  [%s] %s: %s\n", icon, r.Name, r.Message)
}

func printSummary(results []stepResult) error {
	fmt.Fprintln(os.Stderr)

	var failed bool
	for _, r := range results {
		if r.Status == "fail" {
			failed = true
		}
	}

	if failed {
		fmt.Fprintln(os.Stderr, "Setup incomplete. Fix the failures above and re-run 'ma init'.")
		return fmt.Errorf("setup failed")
	}

	fmt.Fprintln(os.Stderr, "Setup complete! Run 'ma <ticket-id>' to get started.")
	return nil
}
