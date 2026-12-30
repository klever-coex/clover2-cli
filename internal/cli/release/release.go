// Package release exposes the read-only release planner through Cobra.
package release

import (
	"github.com/spf13/cobra"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
	core "github.com/klever-coex/clover2-cli/internal/release"
)

func Command() *cobra.Command {
	group := &cobra.Command{Use: "release", Short: "Plan releases from fetched refs without changing the repository"}
	group.AddCommand(prepareCmd(), developmentCmd(), candidateCmd(), promoteCmd())
	return group
}

type resolveFunc func(core.Planner, string) (core.Plan, error)

func planCmd(name, short, flag, help string, resolve resolveFunc) *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use:   name,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, cfg, err := cliapp.Load()
			if err != nil {
				return err
			}
			if root == "" {
				return cliapp.ExitErrorf(cliapp.ExitNoProject, "%v", cliapp.ErrNoProject)
			}
			plan, err := resolve(core.New(root, cfg.Release), input)
			if err != nil {
				return err
			}
			return cliapp.Emit(cmd, plan)
		},
	}
	cmd.Flags().StringVar(&input, flag, "", help)
	cmd.MarkFlagRequired(flag)
	cliapp.PayloadFlags(cmd)
	return cmd
}
