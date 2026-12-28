package cmd

import (
	"fmt"
	"io"

	"github.com/eznix86/ekconf/internal/config"
	"github.com/spf13/cobra"
)

var useCmd = &cobra.Command{
	Use:   "use <name>",
	Short: "Set the active context",
	Long: `Set the active context in config.yaml. This does not modify the encrypted kubeconfig.

The built-in context "none" is always available and points to no cluster. It is
active until another context is selected.

If the context's client certificate has already expired, a warning with the
expiry date is printed to stderr. Expiry is read from config.yaml, so no
password is needed. It is recorded whenever ekconf decrypts the store.`,
	Example: `  ekconf use prod
  ekconf use staging
  ekconf use none`,
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: completeUseContext,
	RunE: func(cmd *cobra.Command, args []string) error {
		contextName := args[0]
		if contextName == config.NoneContext {
			return useNone(cmd.OutOrStdout())
		}

		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}

		if !cfg.ContextExists(contextName) {
			return fmt.Errorf("context '%s' not found", contextName)
		}

		if err := config.SaveCurrent(contextName); err != nil {
			return fmt.Errorf("save current context: %w", err)
		}

		if err := printSwitched(cmd.OutOrStdout(), contextName); err != nil {
			return err
		}

		warnIfExpired(cmd.ErrOrStderr(), contextName, cfg.Contexts[contextName])
		return nil
	},
}

func useNone(w io.Writer) error {
	if err := config.SaveCurrent(""); err != nil {
		return fmt.Errorf("save current context: %w", err)
	}
	return printSwitched(w, config.NoneContext)
}

func printSwitched(w io.Writer, contextName string) error {
	_, err := fmt.Fprintf(w, "Switched to context '%s'\n", contextName)
	return err
}

func completeUseContext(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	names, directive := completeContext(cmd, args, toComplete)
	return append([]string{config.NoneContext}, withoutNone(names)...), directive
}

func init() {
	rootCmd.AddCommand(useCmd)
}
