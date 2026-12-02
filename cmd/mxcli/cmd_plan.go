// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"sort"

	"github.com/mendixlabs/mxcli/mdl/folderpath"
	"github.com/mendixlabs/mxcli/mdl/plan"
	"github.com/mendixlabs/mxcli/model"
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
not modelled.

Without a project the planner cannot tell which documents a folder holds, so
` + "`move folder M.F to Other`" + ` (a folder into another module, with everything in it)
is listed as not modelled. With --use-project it reads the project given by -p,
read-only and without a lock, and plans one move per document the folder holds
there now; documents that scripts applied earlier put in the folder are not
known to it.`,
	Example: `  mxcli plan agent1.mdl agent2.mdl agent3.mdl
  mxcli plan --strict --findings-only a.mdl b.mdl
  mxcli plan -p app.mpr --use-project a.mdl b.mdl`,
	Args: cobra.ArbitraryArgs,
	Run: func(cmd *cobra.Command, args []string) {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Error: plan needs at least two scripts: mxcli plan <a.mdl> <b.mdl> [more files...]")
			os.Exit(2)
		}
		strict, _ := cmd.Flags().GetBool("strict")
		quiet, _ := cmd.Flags().GetBool("findings-only")
		var opts plan.Options
		closeProject := func() {}
		if useProject, _ := cmd.Flags().GetBool("use-project"); useProject {
			projectPath, _ := cmd.Flags().GetString("project")
			if projectPath == "" {
				fmt.Fprintln(os.Stderr, "Error: --use-project needs a project: pass -p app.mpr")
				os.Exit(2)
			}
			folderDocs, closer, err := planFolderDocs(projectPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, "Error:", err)
				os.Exit(2)
			}
			closeProject, opts.FolderDocs = closer, folderDocs
		}
		res, err := plan.AnalyzeFilesWith(args, opts)
		closeProject()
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
	planCmd.Flags().Bool("use-project", false, "Read the project (-p, read-only) to learn what a folder moved into another module holds")
	rootCmd.AddCommand(planCmd)
}

// planFolderDocs opens the project read-only and returns what plan needs of it:
// the documents a folder holds, those in the folders below it included. The
// project is read when first asked and not again; the returned function closes it.
func planFolderDocs(projectPath string) (func(module, folder string) ([]plan.FolderDoc, error), func(), error) {
	b, err := openProjectReadOnly(projectPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s: %w", projectPath, err)
	}
	return func(module, folder string) ([]plan.FolderDoc, error) {
		modules, err := b.ListModules()
		if err != nil {
			return nil, err
		}
		var moduleID model.ID
		for _, m := range modules {
			if m.Name == module {
				moduleID = m.ID
			}
		}
		if moduleID == "" {
			return nil, fmt.Errorf("module %s not found", module)
		}
		folders, err := b.ListFolders()
		if err != nil {
			return nil, err
		}
		container := moduleID
		for _, part := range folderpath.Split(folder) {
			var next model.ID
			for _, f := range folders {
				if f.ContainerID == container && f.Name == part {
					next = f.ID
				}
			}
			if next == "" {
				return nil, fmt.Errorf("folder %s not found in %s", folder, module)
			}
			container = next
		}
		inside := map[model.ID]bool{container: true}
		for grew := true; grew; {
			grew = false
			for _, f := range folders {
				if inside[f.ContainerID] && !inside[f.ID] {
					inside[f.ID], grew = true, true
				}
			}
		}
		units, err := b.ListDocumentUnits()
		if err != nil {
			return nil, err
		}
		var docs []plan.FolderDoc
		for _, u := range units {
			if inside[u.ContainerID] {
				docs = append(docs, plan.FolderDoc{Kind: u.Kind, Name: u.Name})
			}
		}
		sort.Slice(docs, func(i, j int) bool {
			if docs[i].Kind != docs[j].Kind {
				return docs[i].Kind < docs[j].Kind
			}
			return docs[i].Name < docs[j].Name
		})
		return docs, nil
	}, func() { _ = b.Disconnect() }, nil
}
