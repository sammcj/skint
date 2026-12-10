package tui

import (
	"fmt"
	"net/http"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/secrets"
)

// runProgram runs model; its View sets full screen.
func runProgram(model *Model) (*ConfigResult, error) {
	finalModel, err := tea.NewProgram(model).Run()
	if err != nil {
		return nil, fmt.Errorf("TUI error: %w", err)
	}

	m, ok := finalModel.(*Model)
	if !ok {
		return nil, fmt.Errorf("TUI returned unexpected model type: %T", finalModel)
	}

	return &ConfigResult{
		Done:             m.IsDone(),
		Action:           m.GetResultAction(),
		SelectedProvider: m.GetSelectedProvider(),
		StaleKeys:        m.staleKeys,
	}, nil
}

// ConfigResult holds the result of the TUI
type ConfigResult struct {
	Done             bool
	Action           string // "", "test", "launch"
	SelectedProvider string
	StaleKeys        []string // secret names to delete once the config is saved
}

// LaunchFunc is called to launch claude with a specific provider.
// The caller (root command) provides this, wiring up the launcher and secrets.
type LaunchFunc func(providerName string) error

// RunInteractive runs the full interactive TUI for configuration.
// Loops back to the TUI after test actions; exits on quit or launch.
func RunInteractive(cfg *config.Config, secretsMgr *secrets.Manager, saveFn func() error, launchFn LaunchFunc) error {
	return runLoop(func() *Model { return NewModel(cfg, secretsMgr) }, cfg, secretsMgr, saveFn, launchFn)
}

// RunInteractiveFor is RunInteractive opened on one provider's config screen.
// providerName "custom" opens the add-custom-provider form. Returns an error,
// without starting the TUI, for an unknown provider.
func RunInteractiveFor(cfg *config.Config, secretsMgr *secrets.Manager, providerName string, saveFn func() error, launchFn LaunchFunc) error {
	if err := NewModel(cfg, secretsMgr).openProvider(providerName); err != nil {
		return err
	}
	newModel := func() *Model {
		m := NewModel(cfg, secretsMgr)
		_ = m.openProvider(providerName)
		return m
	}
	return runLoop(newModel, cfg, secretsMgr, saveFn, launchFn)
}

func runLoop(newModel func() *Model, cfg *config.Config, secretsMgr *secrets.Manager, saveFn func() error, launchFn LaunchFunc) error {
	for {
		result, err := runProgram(newModel())
		if err != nil {
			return err
		}

		if result.Done {
			if err := saveFn(); err != nil {
				return fmt.Errorf("failed to save config: %w", err)
			}
			// A rename stored the key under the new name; the old secret is
			// only safe to delete now the config no longer points at it.
			for _, name := range result.StaleKeys {
				_ = secretsMgr.Delete(name)
			}
		}

		switch result.Action {
		case "launch":
			providerName := cfg.DefaultProvider
			if providerName == "" || providerName == "native" {
				return launchFn("")
			}
			return launchFn(providerName)

		case "test":
			runProviderTests(cfg)
			// Loop back to TUI
			continue

		default:
			// Normal quit
			return nil
		}
	}
}

// runProviderTests tests connectivity to all configured providers
func runProviderTests(cfg *config.Config) {
	fmt.Print("\033[H\033[2J")
	fmt.Println("Testing Provider Connectivity")
	fmt.Println("-----------------------------")
	fmt.Println()

	tested := 0
	ok := 0
	failed := 0

	for _, p := range cfg.Providers {
		if !p.IsConfigured() {
			continue
		}

		testURL := p.BaseURL
		if testURL == "" {
			if p.Name == "native" {
				testURL = "https://api.anthropic.com"
			} else {
				continue
			}
		}

		tested++
		fmt.Printf("  %-20s ", p.DisplayName)

		client := &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}

		resp, err := client.Get(testURL)
		if err != nil {
			fmt.Printf("✗ unreachable (%v)\n", err)
			failed++
			continue
		}
		resp.Body.Close()

		fmt.Printf("✓ reachable (HTTP %d)\n", resp.StatusCode)
		ok++
	}

	if tested == 0 {
		fmt.Println("  No configured providers to test.")
	}

	fmt.Println()
	fmt.Printf("Results: %d reachable, %d failed\n", ok, failed)
	fmt.Println()
	fmt.Println("Press Enter to return to Skint...")
	_, _ = fmt.Scanln()
}
