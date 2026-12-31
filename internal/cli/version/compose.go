package version

import (
	"github.com/spf13/cobra"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
	core "github.com/klever-coex/clover2-cli/internal/version"
)

func composeCmd() *cobra.Command {
	var ref, mode, series, reachable string
	var latestRC, latestStable bool

	cmd := &cobra.Command{
		Use:   "compose",
		Short: "Compose the full version from the git context",
		RunE: func(cmd *cobra.Command, args []string) error {
			root, cfg, err := requireProject()
			if err != nil {
				return err
			}

			var payload map[string]any
			if series != "" || reachable != "" {
				if latestRC == latestStable || ref != "" || mode != "" {
					return cliapp.ExitErrorf(cliapp.ExitBadArgument, "use --series or --reachable-from with exactly one --latest-* flag and no --mode or --ref")
				}
				payload, err = core.LatestTag(root, latestRC, series, reachable)
			} else {
				payload, err = core.Compose(root, cfg, ref, mode, latestRC, latestStable)
			}
			if err != nil {
				return err
			}

			return cliapp.Emit(cmd, cliapp.Payload(payload))
		},
	}

	cmd.Flags().StringVar(&ref, "ref", "", "git ref: refs/tags/vX, refs/heads/... or bare vX tag")
	cmd.Flags().StringVar(&mode, "mode", "", "build mode: develop, master, release, pre-release")
	cmd.Flags().BoolVar(&latestRC, "latest-rc", false, "report the newest rc tag")
	cmd.Flags().BoolVar(&latestStable, "latest-stable", false, "report the newest stable tag")
	cmd.Flags().StringVar(&series, "series", "", "limit --latest-* to major.minor")
	cmd.Flags().StringVar(&reachable, "reachable-from", "", "limit --latest-* to ancestors of this ref")
	cliapp.PayloadFlags(cmd)

	return cmd
}
