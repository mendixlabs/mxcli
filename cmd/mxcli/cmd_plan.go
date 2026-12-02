// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"

	"github.com/mendixlabs/mxcli/mdl/plan"
	"github.com/spf13/cobra"
)

var planCmd = &cobra.Command{
	Use:   "plan <a.mdl> <b.mdl> [more files...]",
	Short: "Predict where several MDL scripts collide, from the scripts alone",
	Long: `Predict, without a project and without running anything, what each script
touches and where two of them collide. The files are read in the order given,
which is the order they would be applied in (mxcli exec a.mdl b.mdl ...).

  CONFLICT  the same property of the same element set by two scripts, a
            document rewritten by both, a script that uses what another one
            drops or renames before it, or that needs a document created by a
            script that comes AFTER it
  ORDER     both are fine but the apply order decides the result (inserts at the
            same anchor, a grant applied before the document is rewritten)
  DEPENDS   a script uses a document another one creates (order is right)

Changes to different elements of one document compose and are not reported.
Statements of a type the planner does not model are listed, and --strict makes
them an error. Exit status: 1 on a conflict, 3 with --strict when something was
not modelled.`,
	Example: `  mxcli plan agent1.mdl agent2.mdl agent3.mdl
  mxcli plan --strict --findings-only a.mdl b.mdl`,
	Args: cobra.ArbitraryArgs,
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: plan needs at least two scripts: mxcli plan <a.mdl> <b.mdl> [more files...]")
			os.Exit(2)
		}
		strict, _ := cmd.Flags().GetBool("strict")
		quiet, _ := cmd.Flags().GetBool("findings-only")
		res, err := plan.AnalyzeFiles(args)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(2)
		}
		if quiet {
			res.WriteFindings(os.Stdout)
		} else {
			res.Write(os.Stdout)
		}
		switch {
		case res.Conflicts() > 0:
			os.Exit(1)
		case strict && len(res.Unmodelled) > 0:
			os.Exit(3)
		}
	},
}

func init() {
	planCmd.Flags().Bool("strict", false, "Exit 3 when a statement type is not modelled by the planner")
	planCmd.Flags().Bool("findings-only", false, "Print only the findings, not what each script touches")
	rootCmd.AddCommand(planCmd)
}
