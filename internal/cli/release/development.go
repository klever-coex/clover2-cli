package release

import (
	"github.com/spf13/cobra"

	core "github.com/klever-coex/clover2-cli/internal/release"
)

func developmentCmd() *cobra.Command {
	return planCmd("development", "Plan the next development base", "version", "development base X.Y.Z", core.Planner.Development)
}
