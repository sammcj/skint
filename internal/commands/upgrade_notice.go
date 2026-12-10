package commands

import (
	"bufio"
	"fmt"
	"io"
	"os"

	"github.com/sammcj/skint/internal/config"
	"golang.org/x/term"
)

// newConfigOptions describes per-provider settings added since config 1.0,
// shown once after an upgrade so users know what they can now set.
var newConfigOptions = []string{
	"model_mappings: map Claude Code's opus, sonnet, haiku, fable and subagent tiers to provider model IDs (unmapped tiers use the provider's main model)",
	"model_names: labels for opus, sonnet, haiku and fable in Claude Code's /model picker",
	"env: extra variables passed to claude, e.g. CLAUDE_CODE_EFFORT_LEVEL or CLAUDE_CODE_AUTO_COMPACT_WINDOW",
}

// writeUpgradeNotice tells the user what a config upgrade changed and which
// new options they may want to set.
func writeUpgradeNotice(w io.Writer, u *config.UpgradeResult, configFile string, quiet bool) {
	if u.SaveErr != nil {
		// Shown on every run until the file is writable, so keep it to a line
		fmt.Fprintf(w, "skint: %s uses config %s; upgraded in memory only (%v)\n", configFile, u.From, u.SaveErr)
		return
	}
	if quiet {
		fmt.Fprintf(w, "skint: upgraded %s to config %s (backup: %s)\n", configFile, u.To, u.Backup)
		return
	}
	fmt.Fprintf(w, "\nskint upgraded your config from %s to %s.\n  File:   %s\n  Backup: %s\n", u.From, u.To, configFile, u.Backup)
	if len(u.Notes) > 0 {
		fmt.Fprintln(w, "\nChanges:")
		for _, n := range u.Notes {
			fmt.Fprintf(w, "  - %s\n", n)
		}
	}
	fmt.Fprintln(w, "\nNew per-provider options in config.yaml:")
	for _, o := range newConfigOptions {
		fmt.Fprintf(w, "  - %s\n", o)
	}
	fmt.Fprintln(w, "\nIf you use skint-<provider> scripts, re-run 'skint generate-scripts' to pick up these changes.")
	fmt.Fprintln(w, "See the README's \"Upgrading\" and \"Model tiers\" sections for details and examples.")
}

// showUpgradeNotice prints the notice to stderr. In an interactive terminal it
// waits for Enter so the TUI or claude doesn't clear it before it's read.
func showUpgradeNotice(cc *CmdContext) {
	u := cc.ConfigMgr.Upgrade()
	if u == nil {
		return
	}
	writeUpgradeNotice(os.Stderr, u, cc.ConfigMgr.ConfigFile(), cc.Quiet)
	if u.SaveErr != nil || cc.Quiet || cc.NoInput || !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stderr.Fd())) {
		return
	}
	fmt.Fprint(os.Stderr, "\nPress Enter to continue...")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}
