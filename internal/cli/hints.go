package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

// withHint adds what to do next to an API problem whose code, or one of
// whose field error codes, is in hints. Any other error is returned as is.
func withHint(err error, hints map[string]string) error {
	var p *api.Problem
	if err == nil || !errors.As(err, &p) {
		return err
	}
	if h, ok := hints[p.Code]; ok {
		return fmt.Errorf("%w\n%s", err, h)
	}
	for _, fe := range p.Errors {
		if h, ok := hints[fe.Code]; ok {
			return fmt.Errorf("%w\n%s", err, h)
		}
	}
	return err
}

// notEnabled is the hint for a product that is turned on per organization.
func notEnabled(product string) string {
	return product + " is not turned on for your organization yet. Contact Pantech support to request access."
}

// completeFlag offers a flag's fixed values in shell completion.
func completeFlag(cmd *cobra.Command, flag string, values ...string) {
	_ = cmd.RegisterFlagCompletionFunc(flag, cobra.FixedCompletions(values, cobra.ShellCompDirectiveNoFileComp))
}
