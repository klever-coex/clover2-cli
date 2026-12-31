package release

import (
	"github.com/spf13/cobra"

	core "github.com/klever-coex/clover2-cli/internal/release"
)

func promoteCmd() *cobra.Command {
	return planCmd("promote", "Plan a stable release of the exact candidate commit", "from", "source RC tag", core.Planner.Promote)
}
