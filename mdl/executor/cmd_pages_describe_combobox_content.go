// SPDX-License-Identifier: Apache-2.0

package executor

import "strings"

// A combo box's custom content (ako/mxcli#1744).
//
// Custom content is how a combo box shows more than one attribute per option:
// a widgets-typed property per option source — optionsSourceAssociationCustomContent,
// optionsSourceDatabaseCustomContent — rendered once per option, so its
// widgets bind to the OPTION entity, not to the object the combo box edits.
// Each belongs to one mode of the definition (its `childSlots`), which is what
// makes the block writable and the other mode's block a refusal (MDL-WIDGET30).
//
// describe prints the content of the mode it describes the combo box in, as the
// block that writes it, so a describe → exec round trip restates it. It used to
// print only the content TYPE and a NOT SHOWN note: the passthrough kept the
// content of an unchanged combo box, and a changed one was refused
// (ako/mxcli#1648) — the content could not be restated, so the rebuild would
// have deleted it.

// comboBoxDescribedMode is the definition's mode a described combo box
// re-executes in: database mode when its own datasource is printed under its
// key, association mode when the generic `DataSource:` clause is printed, and
// none otherwise — an enumeration combo box, or one whose option list is not
// set, which exec cannot put back in the stored mode.
func comboBoxDescribedMode(widget *rawWidget, database bool) *WidgetMode {
	name := ""
	switch {
	case database && len(widget.NamedDataSources) > 0:
		name = "database"
	case !database && widget.DataSource != nil:
		name = "association"
	default:
		return nil
	}
	def := comboBoxDefinition()
	if def == nil {
		return nil
	}
	for i := range def.Modes {
		if def.Modes[i].Name == name {
			return &def.Modes[i]
		}
	}
	return nil
}

// comboBoxCustomContent reads the stored content of the mode's slots, under
// the keyword the definition declares for them; optionEntity is the entity of
// the mode's option list, which the custom content's widgets bind to, and
// outerEntity the combo box's own context, which the menu footer's bind to
// (ako/mxcli#3105). With no mode described — an enumeration combo box — only
// the footer is printed: it belongs to every mode.
func comboBoxCustomContent(ctx *ExecContext, w map[string]any, mode *WidgetMode, optionEntity, outerEntity string) []rawChildSlot {
	var out []rawChildSlot
	if mode != nil {
		out = comboBoxSlotContent(ctx, w, mode.ChildSlots, optionEntity, false)
	}
	if def := comboBoxDefinition(); def != nil && len(def.Modes) > 0 {
		out = append(out, comboBoxSlotContent(ctx, w, def.Modes[0].ChildSlots, outerEntity, true)...)
	}
	return out
}

// comboBoxMenuFooter is the combo box's menu footer slot: shown once, in the
// combo box's own context, in every mode.
const comboBoxMenuFooter = "menuFooterContent"

// comboBoxSlotContent reads the stored content of slots, bound to entity:
// the footer slot alone when footer is set, every other slot otherwise.
func comboBoxSlotContent(ctx *ExecContext, w map[string]any, slots []ChildSlotMapping, entity string, footer bool) []rawChildSlot {
	var out []rawChildSlot
	for _, cs := range extractChildSlots(ctx, w, entity) {
		for _, slot := range slots {
			if strings.EqualFold(slot.PropertyKey, comboBoxMenuFooter) != footer {
				continue
			}
			// Content under a switch that is off is hidden, and a block
			// re-executes as content that is shown — the write turns the
			// switch on. It stays named in the note instead.
			if sw := slot.Switch; sw != nil {
				if v := extractCustomWidgetPropertyString(ctx, w, sw.PropertyKey); v == "" || strings.EqualFold(v, sw.Off) {
					continue
				}
			}
			if strings.EqualFold(cs.PropertyKey, slot.PropertyKey) {
				cs.Keyword = strings.ToLower(slot.MDLContainer)
				out = append(out, cs)
			}
		}
	}
	return out
}

// withoutDescribedContent drops from hidden the content printed as a block.
func withoutDescribedContent(hidden []rawHiddenContent, printed []rawChildSlot) []rawHiddenContent {
	if len(printed) == 0 {
		return hidden
	}
	var out []rawHiddenContent
	for _, hc := range hidden {
		described := false
		for _, cs := range printed {
			if strings.EqualFold(cs.PropertyKey, hc.Property) {
				described = true
				break
			}
		}
		if !described {
			out = append(out, hc)
		}
	}
	return out
}
