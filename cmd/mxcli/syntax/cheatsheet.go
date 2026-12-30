// SPDX-License-Identifier: Apache-2.0

package syntax

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// The cheat sheet is `mxcli syntax cheatsheet`: the whole language on one page,
// one working example per common statement and the mistakes agents make most
// (ako/mxcli#3367). An agent that built a 111-story app called `mxcli syntax`
// 51 times, one topic at a time, because nothing showed the language at a
// glance.
//
// It holds no MDL of its own for the statements. Each example is the first
// block of a registered topic's Example, which TestExamplesParse already holds
// to the parser and to `check --deprecations=error` — so the page cannot teach a
// spelling the registry has moved on from. The mistakes are the one part
// written here, and TestCheatsheetMistakes holds both halves of each: the wrong
// form must draw the code it names, the right one must pass.

// CheatsheetEntry is one statement on the cheat sheet.
type CheatsheetEntry struct {
	Label string `json:"label"`
	// Path is the registry topic the example is taken from, and the one to
	// open for the full syntax.
	Path    string `json:"path"`
	Example string `json:"example"`
}

// cheatsheetTopics lists the statements on the page, in reading order: the
// domain model, then logic, then UI, then security and navigation, then tests.
var cheatsheetTopics = []struct{ label, path string }{
	{"Entity", "domain-model.entity.create"},
	{"Association", "domain-model.association.create"},
	{"Enumeration", "domain-model.enumeration.create"},
	{"Constant", "domain-model.constant.create"},
	{"Microflow", "microflow.create"},
	{"Nanoflow", "microflow.nanoflow"},
	{"Variables", "microflow.variables"},
	{"Retrieve", "microflow.retrieve"},
	{"If / else", "microflow.control-flow"},
	{"Lists", "microflow.list-operations"},
	{"Call a microflow", "microflow.call"},
	{"Page", "page"},
	{"Snippet", "snippet.create"},
	{"Layout", "layout"},
	{"Module role", "security.module-role"},
	{"Entity access", "security.entity-access"},
	{"Microflow access", "security.microflow-access"},
	{"Page access", "security.page-access"},
	{"Navigation", "navigation.create"},
	{"Test", "microflow.testflow"},
}

// CheatsheetMistake is a common mistake with its correct form.
type CheatsheetMistake struct {
	Title string `json:"title"`
	// Code is what `mxcli check` reports for Wrong; "" when it is a parse
	// error, whose message carries the fix.
	Code string `json:"code,omitempty"`
	// CE is the Studio Pro / mxbuild error the mistake builds as.
	CE    string `json:"ce,omitempty"`
	Wrong string `json:"wrong,omitempty"`
	Right string `json:"right"`
	// Read names the skill (and its page) that explains the rule.
	Read string `json:"read"`

	// host is where the snippets sit when they are checked: "microflow",
	// "function" (a microflow returning Boolean) or "statement".
	host string
	// projectOnly: the code is reported only by `check -p`, against a project,
	// so the test can hold Right to the parser alone.
	projectOnly bool
}

// cheatsheetMistakes is the list from ako/mxcli#3367, measured in an agent
// session. `folder` placement is not here: it is a statement's syntax, shown by
// `mxcli syntax document-folder`.
var cheatsheetMistakes = []CheatsheetMistake{
	{
		Title: "return inside a loop",
		Code:  "MDL062", CE: "CE0068",
		Wrong: "loop $Item in $Orders\nbegin\n  if $Item/IsLate then\n    return true;\n  end if;\nend loop;\nreturn false;",
		Right: "declare $Found boolean = false;\nloop $Item in $Orders\nbegin\n  if $Item/IsLate then\n    set $Found = true;\n    break;\n  end if;\nend loop;\nreturn $Found;",
		Read:  "write-microflows (reference/pitfalls.md)",
		host:  "function",
	},
	{
		Title: "declaring an object variable",
		Code:  "MDL043", CE: "CE0053",
		Wrong: "declare $NewOrder Shop.Order;",
		Right: "$NewOrder = create Shop.Order (Number = $Number);",
		Read:  "cheatsheet-variables",
		host:  "microflow",
	},
	{
		Title: "assignment without set (mdl 1)",
		Wrong: "declare $Count integer = 0;\n$Count = $Count + 1;",
		Right: "declare $Count integer = 0;\nset $Count = $Count + 1;",
		Read:  "cheatsheet-variables",
		host:  "microflow",
	},
	{
		Title: "enumeration case without (empty); there is no else",
		Code:  "MDL056", CE: "CE0079",
		Wrong: "case $Order/Status\n  when Open then\n    log info 'open';\n  when Closed then\n    log info 'closed';\nend case;",
		Right: "case $Order/Status\n  when Open then\n    log info 'open';\n  when Closed then\n    log info 'closed';\n  when (empty) then\n    log info 'not set';\nend case;",
		Read:  "write-microflows (reference/control-flow.md)",
		host:  "microflow",
	},
	{
		Title: "a brace in a text is read as a parameter; {{ is a literal brace",
		Code:  "MDL-TEMPLATE02", CE: "CE0712",
		Wrong: "log info node 'Orders' 'Order {number} not found';",
		Right: "log info node 'Orders' 'Order {1} not found' with ({1} = $Number);",
		Read:  "write-microflows (reference/pitfalls.md)",
		host:  "microflow",
	},
	{
		Title: "a data view directly in a layout; it goes on the page",
		Code:  "MDL-LAYOUT01", CE: "CE6086",
		Wrong: "create layout Shop.App_Default (layouttype: 'Responsive') {\n  dataview dvOrder (DataSource: $currentObject) {\n    placeholder Main\n  }\n};",
		Right: "create layout Shop.App_Default (layouttype: 'Responsive') {\n  placeholder Main\n};",
		Read:  "write-layouts",
		host:  "statement",
	},
	{
		Title: "a flow used from a page or menu with no role allowed to run it",
		Code:  "MDL-SEC21", CE: "CE0106",
		Right: "grant execute on microflow Shop.ACT_Order_Save to Shop.User;",
		Read:  "manage-security, check-syntax",
		host:  "statement", projectOnly: true,
	},
}

// IsCheatsheet reports whether the topic words ask for the cheat sheet.
func IsCheatsheet(args []string) bool {
	words := topicWords(args)
	if len(words) == 0 || len(words) > 2 {
		return false
	}
	switch strings.Join(words, "-") {
	case "cheatsheet", "cheat-sheet", "cheat":
		return true
	}
	return false
}

// Cheatsheet returns the statements on the cheat sheet, each with the first
// example block of its topic. A topic that is missing from the registry is
// left out here and failed by TestCheatsheetTopicsExist.
func Cheatsheet() []CheatsheetEntry {
	var out []CheatsheetEntry
	for _, t := range cheatsheetTopics {
		f := ByPath(t.path)
		if f == nil {
			continue
		}
		out = append(out, CheatsheetEntry{Label: t.label, Path: t.path, Example: firstExampleBlock(f.Example)})
	}
	return out
}

// CheatsheetMistakes returns the common mistakes on the cheat sheet.
func CheatsheetMistakes() []CheatsheetMistake {
	return append([]CheatsheetMistake(nil), cheatsheetMistakes...)
}

// CheatsheetMistakeHost wraps a mistake's snippet in the statement it is
// written for, so it can be parsed and checked on its own.
func CheatsheetMistakeHost(m CheatsheetMistake, snippet string) string {
	const params = "($Orders: list of Shop.Order, $Order: Shop.Order, $Number: String)"
	switch m.host {
	case "function":
		return "mdl 1;\ncreate microflow Shop.Probe " + params + " returns Boolean\nbegin\n" + snippet + "\nend;"
	case "microflow":
		return "mdl 1;\ncreate microflow Shop.Probe " + params + "\nbegin\n" + snippet + "\nend;"
	default:
		return "mdl 1;\n" + snippet
	}
}

// CheatsheetMistakeProjectOnly reports whether the mistake's code is reported
// only against a project (`check -p`).
func CheatsheetMistakeProjectOnly(m CheatsheetMistake) bool { return m.projectOnly }

// firstExampleBlock is the first blank-line-separated block of an Example that
// holds a statement, without the `mdl 1;` header (the page states it once) and
// without the comment lines that open the block, which introduce the topic
// rather than the statement. A comment between statements stays: it says how
// the next one differs ("OR MODIFY makes a script re-runnable").
func firstExampleBlock(example string) string {
	for _, block := range strings.Split(example, "\n\n") {
		var lines []string
		for _, line := range strings.Split(block, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.EqualFold(trimmed, "mdl 1;") {
				continue
			}
			if len(lines) == 0 && strings.HasPrefix(trimmed, "--") {
				continue
			}
			lines = append(lines, strings.TrimRight(line, " \t"))
		}
		// Comments after the last statement belong to the next block's idea.
		for len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "--") {
			lines = lines[:len(lines)-1]
		}
		if len(lines) > 0 {
			return strings.Join(lines, "\n")
		}
	}
	return ""
}

// WriteCheatsheet writes the cheat sheet as text.
func WriteCheatsheet(w io.Writer) {
	fmt.Fprintln(w, "MDL cheat sheet")
	fmt.Fprintln(w, "═══════════════")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "One working example per common statement. Start every script with `mdl 1;`.")
	fmt.Fprintln(w, "Full syntax for each: mxcli syntax <topic> (the topic is in brackets).")
	for _, e := range Cheatsheet() {
		fmt.Fprintf(w, "\n%s  [%s]\n%s\n", e.Label, e.Path, e.Example)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Common mistakes")
	fmt.Fprintln(w, "───────────────")
	for _, m := range cheatsheetMistakes {
		codes := strings.Trim(m.Code+", "+m.CE, ", ")
		if codes == "" {
			codes = "parse error"
		}
		fmt.Fprintf(w, "\n%s  (%s; skill: %s)\n", m.Title, codes, m.Read)
		if m.Wrong != "" {
			fmt.Fprintf(w, "  wrong:\n%s\n", indent(m.Wrong, "    "))
		}
		fmt.Fprintf(w, "  right:\n%s\n", indent(m.Right, "    "))
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "More fixes by error: skills cheatsheet-errors and cheatsheet-variables.")
	fmt.Fprintln(w, "Validate before running: mxcli check script.mdl [-p app.mpr]")
}

// WriteCheatsheetJSON writes the cheat sheet as JSON.
func WriteCheatsheetJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		Statements []CheatsheetEntry   `json:"statements"`
		Mistakes   []CheatsheetMistake `json:"mistakes"`
	}{Cheatsheet(), cheatsheetMistakes})
}

func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = prefix + l
	}
	return strings.Join(lines, "\n")
}
