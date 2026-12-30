package version

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
	core "github.com/klever-coex/clover2-cli/internal/version"
)

type storeRow struct {
	Reference string `json:"reference"`
	Version   string `json:"version"`
	Drift     bool   `json:"drift"`
}

type statusResult struct {
	canon string
	rows  []storeRow
}

func (r statusResult) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "canonical: %s\n", r.canon)

	for _, row := range r.rows {
		suffix := ""
		if row.Drift {
			suffix = "  (drift)"
		}

		fmt.Fprintf(&b, "%s: %s%s\n", row.Reference, row.Version, suffix)
	}

	return strings.TrimSuffix(b.String(), "\n")
}

func (r statusResult) Data() any {
	inSync := true
	for _, row := range r.rows {
		inSync = inSync && !row.Drift
	}

	return map[string]any{
		"version": r.canon,
		"in_sync": inSync,
		"stores":  r.rows,
	}
}

func statusCmd() *cobra.Command {
	return reportCmd("status", "Show canonical version, stores and drift", false)
}

func reportCmd(use, short string, strict bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use,
		Args:  cobra.NoArgs,
		Short: short,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, cfg, err := requireProject()
			if err != nil {
				return err
			}

			canon, err := core.RequireCanon(cfg)
			if err != nil {
				return err
			}

			discover := core.Discover
			if strict {
				discover = core.DiscoverStrict
			}
			stores, err := discover(root, cfg.Exclude)
			if err != nil {
				return err
			}

			res := statusResult{canon: canon.String()}
			for _, s := range stores {
				v, err := s.Read()
				if err != nil {
					return err
				}

				res.rows = append(res.rows, storeRow{
					Reference: s.Reference(),
					Version:   v.String(),
					Drift:     v.String() != canon.String(),
				})
			}

			if err := cliapp.Emit(cmd, res); err != nil {
				return err
			}
			if strict {
				for _, row := range res.rows {
					if row.Drift {
						return fmt.Errorf("version mismatch in %s: got %s, expected %s", row.Reference, row.Version, res.canon)
					}
				}
			}
			return nil
		},
	}

	cliapp.PayloadFlags(cmd)
	return cmd
}
