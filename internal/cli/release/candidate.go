package release

import (
	"github.com/spf13/cobra"

	core "github.com/klever-coex/clover2-cli/internal/release"
)

func candidateCmd() *cobra.Command {
	var expected string
	cmd := planCmd("candidate", "Plan the next release candidate", "version", "release base X.Y.Z", func(p core.Planner, v string) (core.Plan, error) {
		return p.Candidate(v, expected)
	})
	cmd.Flags().StringVar(&expected, "expect-tag", "", "fail if the next tag differs from this value")
	return cmd
}
