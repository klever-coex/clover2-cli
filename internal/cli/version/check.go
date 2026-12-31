package version

import "github.com/spf13/cobra"

func checkCmd() *cobra.Command {
	return reportCmd("check", "Fail on unreadable or inconsistent package versions", true)
}
