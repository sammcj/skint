package commands

import (
	"fmt"
	"net/http"
	"time"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// NewTestCmd creates the test command
func NewTestCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "test [provider]",
		Short: "Test provider connectivity",
		Long: `Test connectivity to LLM providers by making HTTP requests
to their API endpoints. Exits non-zero if any tested provider is
unreachable or missing its API key.`,
		Args: cobra.MaximumNArgs(1),
		RunE: runTest,
	}
}

// Test outcomes.
const (
	testReachable     = "reachable"
	testUnreachable   = "unreachable"
	testNotConfigured = "not configured"
	testSkipped       = "skipped"
)

type testResult struct {
	status     string
	statusCode int
	errMsg     string
}

func (r testResult) failed() bool {
	return r.status == testUnreachable || r.status == testNotConfigured
}

func runTest(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)
	providersToTest := cc.Cfg.Providers
	if len(args) > 0 {
		p := cc.Cfg.GetProvider(args[0])
		if p == nil {
			return fmt.Errorf("provider not found: %s", args[0])
		}
		providersToTest = []*config.Provider{p}
	}

	if len(providersToTest) == 0 {
		if cc.Cfg.OutputFormat == config.FormatJSON {
			return cc.Output(map[string]any{"results": []any{}})
		}
		ui.Warning("No providers to test")
		return nil
	}

	if cc.Cfg.OutputFormat == config.FormatHuman {
		fmt.Println()
		ui.Log("%s", ui.Bold("Testing Providers"))
		ui.Separator(40)
	}

	results := make([]map[string]any, 0, len(providersToTest))
	counts := map[string]int{}
	for _, p := range providersToTest {
		r := checkProvider(p)
		counts[r.status]++
		switch cc.Cfg.OutputFormat {
		case config.FormatJSON:
			results = append(results, map[string]any{
				"name":        p.Name,
				"status":      r.status,
				"reachable":   r.status == testReachable,
				"status_code": r.statusCode,
				"error":       r.errMsg,
			})
		case config.FormatPlain:
			status := "ok"
			if r.failed() {
				status = "fail"
			} else if r.status == testSkipped {
				status = "skipped"
			}
			fmt.Printf("%s: %s\n", p.Name, status)
		default:
			printTestResult(p.Name, r)
		}
	}

	if cc.Cfg.OutputFormat == config.FormatJSON {
		if err := cc.Output(map[string]any{"results": results}); err != nil {
			return err
		}
	}
	if cc.Cfg.OutputFormat == config.FormatHuman {
		fmt.Println()
		ui.Log("Results: %s, %s, %d skipped",
			ui.Green(fmt.Sprintf("%d reachable", counts[testReachable])),
			ui.Red(fmt.Sprintf("%d failed", counts[testUnreachable]+counts[testNotConfigured])),
			counts[testSkipped])
	}

	if failed := counts[testUnreachable] + counts[testNotConfigured]; failed > 0 {
		return fmt.Errorf("%d of %d providers failed the connectivity test", failed, len(providersToTest))
	}
	return nil
}

func printTestResult(name string, r testResult) {
	switch r.status {
	case testReachable:
		fmt.Printf("  Testing %-15s %s %s\n", name, ui.Green(ui.Sym.OK+" reachable"), ui.DimString(fmt.Sprintf("(HTTP %d)", r.statusCode)))
	case testNotConfigured:
		fmt.Printf("  Testing %-15s %s\n", name, ui.Yellow("not configured"))
	case testSkipped:
		fmt.Printf("  Testing %-15s %s\n", name, ui.DimString("skipped"))
	default:
		if r.errMsg != "" {
			fmt.Printf("  Testing %-15s %s (%s)\n", name, ui.Red(ui.Sym.Error+" unreachable"), r.errMsg)
		} else {
			fmt.Printf("  Testing %-15s %s\n", name, ui.Red(ui.Sym.Error+" unreachable"))
		}
	}
}

// checkProvider reports whether p is usable: its key is loaded and its
// endpoint answers HTTP.
func checkProvider(p *config.Provider) testResult {
	if p.NeedsAPIKey() && p.GetAPIKey() == "" {
		return testResult{status: testNotConfigured}
	}
	url := testURL(p)
	if url == "" {
		return testResult{status: testSkipped}
	}
	return probeURL(url)
}

// testURL returns the endpoint to probe; native and anthropic have no base URL
// because Claude Code defaults to Anthropic's API.
func testURL(p *config.Provider) string {
	if p.BaseURL != "" {
		return p.BaseURL
	}
	if p.Name == "native" || p.Name == "anthropic" {
		return "https://api.anthropic.com"
	}
	return ""
}

func probeURL(url string) testResult {
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // Don't follow redirects
		},
	}

	resp, err := client.Get(url)
	if err != nil {
		return testResult{status: testUnreachable, errMsg: err.Error()}
	}
	defer resp.Body.Close()

	// Any HTTP response means reachable
	return testResult{status: testReachable, statusCode: resp.StatusCode}
}
