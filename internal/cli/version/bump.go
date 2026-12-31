package version

import (
	"github.com/spf13/cobra"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
	core "github.com/klever-coex/clover2-cli/internal/version"
)

func bumpCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:       "bump {major|minor|patch}",
		Short:     "Bump the canonical version and sync stores",
		ValidArgs: []string{"major", "minor", "patch"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		PreRunE:   cliapp.ValidateOutput("base", "stores_changed", "tag"),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, cfg, err := requireProject()
			if err != nil {
				return err
			}

			payload, err := core.Bump(root, cfg, args[0])
			if err != nil {
				return err
			}

			return cliapp.Emit(cmd, cliapp.Payload(payload))
		},
	}

	cliapp.PayloadFlags(cmd)
	return cmd
}
