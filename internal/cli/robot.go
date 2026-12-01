package cli

import (
	"github.com/spf13/cobra"

	robotcmd "github.com/klever-coex/clover2-cli/internal/cli/robot"
	"github.com/klever-coex/clover2-cli/internal/cliapp"

	"github.com/klever-coex/clover2-cli/robot/protocol"
)

// robotCommand runs 'clover2 robot <name> <command>': the first positional
// argument names the robot and selects the remote (HTTP) caller. Flags are
// parsed by the subcommand, which is invoked directly instead of Execute.
func robotCommand() *cobra.Command {
	var name string

	cmd := &cobra.Command{
		Use:                "robot <name> <command>",
		Short:              "Run a command on a remote robot over HTTP",
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 || args[0][0] == '-' {
				return cmd.Help()
			}

			name = args[0]

			sub, rest, err := cmd.Find(args[1:])
			if err != nil {
				return err
			}

			if sub == cmd {
				if len(rest) == 0 || rest[0][0] == '-' {
					return cmd.Help()
				}

				return cliapp.ExitErrorf(cliapp.ExitBadArgument, "unknown command %q for 'clover2 robot <name>'", rest[0])
			}

			sub.InitDefaultHelpFlag()
			if err := sub.ParseFlags(rest); err != nil {
				return cliapp.ExitErrorf(cliapp.ExitBadArgument, "%v", err)
			}

			if f := sub.Flags().Lookup("help"); f != nil && f.Changed {
				return sub.Help()
			}

			positional := sub.Flags().Args()
			if err := sub.ValidateArgs(positional); err != nil {
				return err
			}

			sub.SetContext(cmd.Context())

			return sub.RunE(sub, positional)
		},
	}

	robotcmd.RemoteFlags(cmd)
	cmd.AddCommand(robotcmd.Commands(func(c *cobra.Command, _ string) (protocol.Caller, error) {
		return robotcmd.Remote(c, name)
	})...)

	return cmd
}
