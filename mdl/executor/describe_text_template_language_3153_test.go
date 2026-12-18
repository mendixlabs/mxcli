// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"
	"testing"
)

// textTemplateValue is a stored WidgetValue whose TextTemplate holds the given
// translations, in that order, and the given parameters.
func textTemplateValue(translations [][2]string, params ...map[string]any) map[string]any {
	items := []any{int32(3)}
	for _, tr := range translations {
		items = append(items, map[string]any{"$Type": "Texts$Translation", "LanguageCode": tr[0], "Text": tr[1]})
	}
	ps := []any{int32(2)}
	for _, p := range params {
		ps = append(ps, p)
	}
	return map[string]any{"TextTemplate": map[string]any{
		"$Type":      "Forms$ClientTemplate",
		"Template":   map[string]any{"$Type": "Texts$Text", "Items": items},
		"Parameters": ps,
	}}
}

// ako/mxcli#3165 — a pluggable widget's text was described in the first stored
// language, so a Dutch-default app showed the English text while `set` compared
// with the Dutch one.
func TestExtractTextTemplateText_DefaultLanguage_3165(t *testing.T) {
	value := textTemplateValue([][2]string{{"en_US", "Select row"}, {"nl_NL", "Selecteer rij"}})
	if got, _ := extractTextTemplateText(ctxWithDefaultLanguage("nl_NL"), value); got != "Selecteer rij" {
		t.Errorf("nl_NL default: got %q, want %q", got, "Selecteer rij")
	}
	// CONTROL: an en_US project is unaffected.
	if got, _ := extractTextTemplateText(ctxWithDefaultLanguage("en_US"), value); got != "Select row" {
		t.Errorf("en_US default: got %q, want %q", got, "Select row")
	}
}

// ako/mxcli#3153 — a Data grid 2 column's tooltip was read from the first
// non-empty translation, and its parameters not at all: a rewrite from DESCRIBE
// failed the build with CE0720, and after the default language's tooltip was
// cleared DESCRIBE printed another language's text as the tooltip.
func TestDataGrid2Column_TooltipParamsAndLanguage_3153(t *testing.T) {
	param := map[string]any{"$Type": "Forms$ClientTemplateParameter", "Expression": "$currentObject/Name"}
	col := map[string]any{"Properties": []any{int32(2), map[string]any{
		"TypePointer": "tp-tooltip",
		"Value":       textTemplateValue([][2]string{{"en_US", "Tip {1}"}, {"nl_NL", "Uitleg {1}"}}, param),
	}}}
	keys := map[string]string{"tp-tooltip": "tooltip"}

	got := extractDataGrid2Column(ctxWithDefaultLanguage("en_US"), col, keys, "")
	if got.Tooltip != "Tip {1}" {
		t.Errorf("Tooltip = %q, want %q", got.Tooltip, "Tip {1}")
	}
	if strings.Join(got.TooltipParams, ",") != "$currentObject/Name" {
		t.Errorf("TooltipParams = %v, want [$currentObject/Name]", got.TooltipParams)
	}

	// The default language's tooltip cleared: no tooltip, not the Dutch text.
	cleared := map[string]any{"Properties": []any{int32(2), map[string]any{
		"TypePointer": "tp-tooltip",
		"Value":       textTemplateValue([][2]string{{"en_US", ""}, {"nl_NL", "Uitleg {1}"}}),
	}}}
	if got := extractDataGrid2Column(ctxWithDefaultLanguage("en_US"), cleared, keys, ""); got.Tooltip != "" {
		t.Errorf("cleared tooltip described as %q, want none", got.Tooltip)
	}
}
