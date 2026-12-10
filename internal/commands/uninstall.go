package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/sammcj/skint/internal/config"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// NewUninstallCmd creates the uninstall command
func NewUninstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove Skint completely",
		Long: `Remove all Skint configuration, data, and generated files.

This will delete:
  - Stored API keys for configured providers (keyring or file store)
  - Configuration directory (~/.config/skint), or only the --config file if given
  - Data directory (~/.local/share/skint)
  - Cache directory (~/.cache/skint)
  - skint and generated skint-* scripts in the bin directory (--bin-dir)

With --output json or plain, pass -y to remove or --dry-run to preview.`,
		RunE: runUninstall,
	}
	cmd.Flags().Bool("dry-run", false, "list what would be removed without deleting anything")
	return cmd
}

// uninstallPlan lists everything uninstall removes.
type uninstallPlan struct {
	Dirs  []string // removed recursively; each ends in "skint"
	Files []string // removed individually
	Keys  []string // stored API key names
}

func (p uninstallPlan) paths() []string {
	return append(append([]string{}, p.Dirs...), p.Files...)
}

func runUninstall(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	format := cc.Cfg.OutputFormat

	if !dryRun && !cc.YesMode && (format != config.FormatHuman || cc.NoInput) {
		return fmt.Errorf("uninstall cannot prompt for confirmation here: pass -y to remove everything or --dry-run to preview")
	}

	plan, err := planUninstall(cc)
	if err != nil {
		return err
	}

	if dryRun {
		return reportUninstall(cc, plan, nil, true)
	}

	if format == config.FormatHuman && !cc.YesMode {
		fmt.Println()
		ui.Log("%s", ui.Bold("Uninstall Skint"))
		fmt.Println()
		printUninstallPlan(plan)
		if !ui.ConfirmDanger("Remove all Skint files", "delete skint") {
			ui.Info("Cancelled")
			return nil
		}
	}

	errs := executeUninstall(cc, plan)
	return reportUninstall(cc, plan, errs, false)
}

// planUninstall collects what to remove. A custom --config file is removed on
// its own (with its upgrade backups), never its directory: it may be ~ or a
// shared folder.
func planUninstall(cc *CmdContext) (uninstallPlan, error) {
	plan := uninstallPlan{Keys: []string{}}

	if cc.cfgFile != "" {
		cfgFile := cc.ConfigMgr.ConfigFile()
		plan.Files = append(plan.Files, cfgFile)
		backups, _ := filepath.Glob(cfgFile + ".v*.bak")
		plan.Files = append(plan.Files, backups...)
	} else {
		plan.Dirs = append(plan.Dirs, cc.ConfigMgr.ConfigDir())
	}

	for _, get := range []func() (string, error){config.GetDataDir, config.GetCacheDir} {
		dir, err := get()
		if err != nil {
			return plan, err
		}
		plan.Dirs = append(plan.Dirs, dir)
	}

	binDir, err := cc.binDir()
	if err != nil {
		return plan, err
	}
	entries, err := os.ReadDir(binDir)
	if err != nil && !os.IsNotExist(err) {
		return plan, fmt.Errorf("failed to read bin directory %s: %w", binDir, err)
	}
	for _, e := range entries {
		if name := e.Name(); name == "skint" || strings.HasPrefix(name, "skint-") {
			plan.Files = append(plan.Files, filepath.Join(binDir, name))
		}
	}

	// Older releases defaulted to ~/bin on macOS. Scripts generated there embed
	// API keys, so find them too.
	if home, err := os.UserHomeDir(); err == nil && runtime.GOOS == "darwin" {
		if legacy := filepath.Join(home, "bin"); legacy != binDir {
			plan.Files = append(plan.Files, generatedScripts(legacy)...)
		}
	}

	for _, p := range cc.Cfg.Providers {
		if _, keyName, ok := strings.Cut(p.APIKeyRef, ":"); ok && keyName != "" {
			plan.Keys = append(plan.Keys, keyName)
		}
	}

	// Report only what is actually there.
	missing := func(p string) bool { _, err := os.Lstat(p); return err != nil }
	plan.Dirs = slices.DeleteFunc(plan.Dirs, missing)
	plan.Files = slices.DeleteFunc(plan.Files, missing)
	return plan, nil
}

// executeUninstall deletes keys first (the file store lives in the data dir),
// then files and directories, returning every failure.
func executeUninstall(cc *CmdContext, plan uninstallPlan) []error {
	var errs []error
	for _, k := range plan.Keys {
		if err := cc.SecretsMgr.Delete(k); err != nil {
			errs = append(errs, fmt.Errorf("delete API key %s: %w", k, err))
		}
	}
	for _, f := range plan.Files {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	for _, d := range plan.Dirs {
		// Guard against a misconfigured XDG variable pointing at a shared dir.
		if filepath.Base(d) != "skint" {
			errs = append(errs, fmt.Errorf("refusing to remove %s: not a skint directory", d))
			continue
		}
		if err := os.RemoveAll(d); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func printUninstallPlan(plan uninstallPlan) {
	ui.Log("This will remove:")
	for _, p := range plan.paths() {
		ui.Dim("  %s %s\n", ui.Sym.Arrow, p)
	}
	for _, k := range plan.Keys {
		ui.Dim("  %s API key: %s\n", ui.Sym.Arrow, k)
	}
	fmt.Println()
}

func reportUninstall(cc *CmdContext, plan uninstallPlan, errs []error, dryRun bool) error {
	errMsgs := make([]string, 0, len(errs))
	for _, e := range errs {
		errMsgs = append(errMsgs, e.Error())
	}

	switch cc.Cfg.OutputFormat {
	case config.FormatJSON:
		if err := cc.Output(map[string]any{
			"dry_run":  dryRun,
			"paths":    plan.paths(),
			"api_keys": plan.Keys,
			"errors":   errMsgs,
		}); err != nil {
			return err
		}
	case config.FormatPlain:
		verb := "removed"
		if dryRun {
			verb = "would remove"
		}
		for _, p := range plan.paths() {
			fmt.Printf("%s: %s\n", verb, p)
		}
		for _, k := range plan.Keys {
			fmt.Printf("%s: api key %s\n", verb, k)
		}
	default:
		if dryRun {
			printUninstallPlan(plan)
			return nil
		}
		// Failures are returned and printed once by main.
		if len(errs) == 0 {
			ui.Success("Skint uninstalled")
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("uninstall incomplete: %w", errors.Join(errs...))
	}
	return nil
}

// generatedScripts returns skint-* files in dir that skint generated, judged by
// the header comment every version has written on line two.
func generatedScripts(dir string) []string {
	entries, _ := os.ReadDir(dir)
	var found []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "skint-") || !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		head := make([]byte, 256)
		n, _ := f.Read(head)
		_ = f.Close()
		if strings.Contains(strings.ToLower(string(head[:n])), "# generated by skint") {
			found = append(found, path)
		}
	}
	return found
}
