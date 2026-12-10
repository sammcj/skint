package commands

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/sammcj/skint/internal/launcher"
	"github.com/sammcj/skint/internal/providers"
	"github.com/sammcj/skint/internal/ui"
	"github.com/spf13/cobra"
)

// NewExecCmd creates the exec command
func NewExecCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "exec <command> [args...]",
		Short: "Execute a command with provider environment",
		Long: `Execute any command with the default provider's environment variables set.

This allows you to run any command (not just Claude) with the provider's
API keys and endpoints configured in the environment. With no default
provider (or "native"), provider variables are removed instead, matching
'skint env'. Skint flags go before the command name.`,
		Example: `  skint exec claude --continue
  skint exec claude --dangerously-skip-permissions
  skint exec env | grep ANTHROPIC
  skint exec /bin/bash -c "echo \$ANTHROPIC_BASE_URL"`,
		Args: cobra.MinimumNArgs(1),
		RunE: runExec,
	}
	// Everything from the command name on belongs to that command.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

func runExec(cmd *cobra.Command, args []string) error {
	cc := GetContext(cmd)

	env, label, err := execEnviron(cc, os.Environ())
	if err != nil {
		return err
	}

	if !cc.Cfg.NoBanner && !cc.Quiet {
		ui.Log("Executing with %s", ui.Green(label))
	}

	command := args[0]
	if command == "claude" {
		if err := launcher.CheckClaude(); err != nil {
			return err
		}
	}

	execCmd := exec.Command(command, args[1:]...)
	execCmd.Env = env
	execCmd.Stdin = os.Stdin
	execCmd.Stdout = os.Stdout
	execCmd.Stderr = os.Stderr

	if err := execCmd.Run(); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exitErr.ExitCode())
		}
		return err
	}
	return nil
}

// execEnviron builds the child environment for the default provider. An empty
// default_provider means native, as it does for 'skint env'.
func execEnviron(cc *CmdContext, base []string) (env []string, label string, err error) {
	name := cc.Cfg.DefaultProvider
	if name == "" || name == "native" {
		return launcher.NativeEnviron(base, launcher.EnvExtras(cc.Cfg)), "native Anthropic", nil
	}

	p, err := cc.ResolveProvider(name)
	if err != nil {
		return nil, "", err
	}
	provider, err := providers.FromConfig(p)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create provider %s: %w", name, err)
	}
	return launcher.ProviderEnviron(base, provider, launcher.EnvExtras(cc.Cfg)), provider.DisplayName(), nil
}
