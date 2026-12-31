package release

import (
	"github.com/spf13/cobra"

	core "github.com/klever-coex/clover2-cli/internal/release"
)

func prepareCmd() *cobra.Command {
	return planCmd("prepare", "Plan the release branch and version PR", "version", "release base X.Y.Z", core.Planner.Prepare)
}
