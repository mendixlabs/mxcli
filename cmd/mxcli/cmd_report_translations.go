// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"

	"github.com/mendixlabs/mxcli/cmd/mxcli/projectreport"
	"github.com/spf13/cobra"
)

var reportTranslationsCmd = newReportKindCmd(reportKindSpec{
	name:  "translations",
	short: "How far each configured language is translated, and what is missing",
	long: `Count, per language the project settings configure, the app's translatable
texts and how many have a translation, read from the catalog:

  languages         texts, translated, missing, and how many of the missing
                    have no words to translate ("{1}"); same-as-default copies
  by module         module x language: what each module misses, the app's
                    modules apart from Marketplace and excluded ones
  missing           the app's documents with untranslated texts, per language,
                    with examples, and how to fill them (describe translations)
  placeholders      translations whose {n} placeholders differ from the
                    default text's
  not configured    languages with texts in the model that the project
                    settings do not configure

Page templates and building blocks are not counted. mx check reports no error
for a missing translation, so this is the check that finds them.

Annotation keys: language:<code> (status accepted: the language ships
incomplete), placeholders:<code>.`,
	example: `  mxcli report translations -p app.mpr -o translations.html
  mxcli report translations -p app.mpr --format json -o translations.json
  mxcli report translations --from translations.json --annotations translations.yaml -o translations.html`,
	flags: scopeFlags,
	collect: func(cmd *cobra.Command, projectPath string) (*projectreport.Envelope, error) {
		exec, cleanup, err := openReportCatalog(projectPath, "full")
		if err != nil {
			return nil, err
		}
		defer cleanup()
		in := projectreport.TranslationsInput{Scope: scopeOptions(cmd)}
		ps, err := exec.Backend().GetProjectSettings()
		if err != nil || ps == nil || ps.Language == nil {
			return nil, fmt.Errorf("the project settings' languages could not be read: %v", err)
		}
		in.Default = ps.Language.DefaultLanguageCode
		for _, l := range ps.Language.Languages {
			if l.Code != "" {
				in.Languages = append(in.Languages, projectreport.TrConfigured{Code: l.Code, CheckCompleteness: l.CheckCompleteness})
			}
		}
		data, err := projectreport.CollectTranslations(exec.Catalog(), in)
		if err != nil {
			return nil, err
		}
		return projectreport.NewEnvelope("translations", reportProjectName(projectPath), reportNow(), version, data,
			projectreport.TranslationsMethod, projectreport.TranslationsLimits, nil)
	},
	render: projectreport.RenderTranslations,
})

func init() {
	reportCmd.AddCommand(reportTranslationsCmd)
}
