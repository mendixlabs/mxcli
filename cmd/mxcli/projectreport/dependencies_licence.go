// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"regexp"
	"strings"
)

// The licence of each Java library (ako/mxcli#2887), read from the jar
// itself: what its pom.xml or OSGi manifest declares, else the licence text
// it bundles. A declared licence is read as an SPDX id; what is not
// recognised is kept as declared and shown as unknown, never guessed.

// Licence classes, most permissive first.
const (
	LicencePermissive     = "permissive"
	LicenceWeakCopyleft   = "weak copyleft"
	LicenceStrongCopyleft = "strong copyleft"
	LicenceUnknown        = "unknown"
)

var licenceRank = map[string]int{LicencePermissive: 0, LicenceWeakCopyleft: 1, LicenceStrongCopyleft: 2, LicenceUnknown: 3}

// classOfLicence classes one SPDX id this file produces.
func classOfLicence(id string) string {
	switch {
	case strings.HasPrefix(id, "AGPL"):
		return LicenceStrongCopyleft
	case strings.HasSuffix(id, "-with-classpath-exception"):
		return LicenceWeakCopyleft
	case strings.HasPrefix(id, "GPL"):
		return LicenceStrongCopyleft
	case strings.HasPrefix(id, "LGPL"), strings.HasPrefix(id, "MPL"), strings.HasPrefix(id, "EPL"), strings.HasPrefix(id, "CDDL"):
		return LicenceWeakCopyleft
	case strings.HasPrefix(id, "Apache"), strings.HasPrefix(id, "BSD"), id == "MIT", id == "ISC", id == "Zlib",
		id == "CC0-1.0", id == "Unlicense", id == "Public-Domain":
		return LicencePermissive
	}
	return LicenceUnknown
}

// LicenceClass is the class of a library offered under these licences. Maven
// reads several licences as a choice ("the user can select any of them"), so
// the most permissive one counts; none is unknown.
func LicenceClass(ids []string) string {
	best := LicenceUnknown
	for _, id := range ids {
		if c := classOfLicence(id); licenceRank[c] < licenceRank[best] {
			best = c
		}
	}
	return best
}

var (
	licenceVersion = regexp.MustCompile(`\d+(?:\.\d+)?`)
	licenceAlso    = regexp.MustCompile(`\s\+\s|\s(?:or|OR|and|AND)\s`)
	wordMIT        = regexp.MustCompile(`\bmit\b`)
	wordGPL        = regexp.MustCompile(`\bgpl`)
	wordEPL        = regexp.MustCompile(`\bepl\b|\bepl-`)
	wordEDL        = regexp.MustCompile(`\bedl\b|\bedl-`)
	wordMPL        = regexp.MustCompile(`\bmpl\b|\bmpl-`)
	wordISC        = regexp.MustCompile(`\bisc\b`)
)

// verOf is the first version in s: "2.1", or "10" read as "1.0" (epl-v10).
func verOf(s, dflt string) string {
	v := licenceVersion.FindString(s)
	switch {
	case v == "":
		return dflt
	case strings.Contains(v, "."):
		return v
	case len(v) == 2:
		return v[:1] + "." + v[1:]
	}
	return v + ".0"
}

func versioned(family, v string) string {
	if v == "" {
		return family
	}
	return family + "-" + v
}

// ParseLicences reads a declared licence value — a pom.xml licence name or
// URL, a Bundle-License header — as SPDX ids, in the order declared.
func ParseLicences(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range splitLicences(s) {
		for _, p := range licenceAlso.Split(part, -1) {
			if id := licenceID(p); id != "" && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

// splitLicences splits on commas outside quotes, rejoining a fragment that
// names no licence to the name before it ("Apache License, Version 2.0"), and reads a Bundle-License entry's
// description when its URL says nothing.
func splitLicences(s string) []string {
	var raw []string
	var b strings.Builder
	quoted := false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ',' && !quoted:
			raw = append(raw, b.String())
			b.Reset()
			continue
		}
		b.WriteRune(r)
	}
	raw = append(raw, b.String())
	var parts []string
	for _, p := range raw {
		if len(parts) > 0 && licenceID(strings.Split(p, ";")[0]) == "" && !strings.Contains(p, "description=") {
			parts[len(parts)-1] += "," + p
			continue
		}
		parts = append(parts, p)
	}
	var out []string
	for _, p := range parts {
		p = strings.ReplaceAll(p, `"`, "")
		if head, attrs, ok := strings.Cut(p, ";"); ok {
			if licenceID(head) != "" {
				p = head
			} else if _, d, ok := strings.Cut(attrs, "description="); ok {
				p = d
			}
		}
		out = append(out, p)
	}
	return out
}

// licenceID reads one licence name or URL.
func licenceID(s string) string {
	l := strings.ToLower(strings.TrimSpace(s))
	if l == "" {
		return ""
	}
	switch {
	case strings.Contains(l, "affero") || strings.Contains(l, "agpl"):
		return "AGPL-" + verOf(l, "3.0")
	case strings.Contains(l, "lesser") || strings.Contains(l, "lgpl") || strings.Contains(l, "library general"):
		return versioned("LGPL", verOf(l, ""))
	case (wordGPL.MatchString(l) || strings.Contains(l, "general public license")) &&
		(strings.Contains(l, "classpath") || strings.Contains(l, "cpe")):
		return "GPL-2.0-with-classpath-exception"
	case wordGPL.MatchString(l) || strings.Contains(l, "general public license"):
		return versioned("GPL", verOf(l, ""))
	case strings.Contains(l, "eclipse distribution") || wordEDL.MatchString(l):
		return "BSD-3-Clause"
	case strings.Contains(l, "eclipse public") || wordEPL.MatchString(l):
		return versioned("EPL", verOf(l, ""))
	case strings.Contains(l, "mozilla") || wordMPL.MatchString(l):
		return versioned("MPL", verOf(l, ""))
	case strings.Contains(l, "cddl") || strings.Contains(l, "common development and distribution"):
		return "CDDL-" + verOf(l, "1.0")
	case strings.Contains(l, "apache"):
		if verOf(l, "2.0") == "1.1" {
			return "Apache-1.1"
		}
		return "Apache-2.0"
	case wordMIT.MatchString(l) || strings.Contains(l, "bouncy castle"):
		return "MIT"
	case strings.Contains(l, "bsd"):
		switch {
		case strings.Contains(l, "3") || strings.Contains(l, "new") || strings.Contains(l, "revised") || strings.Contains(l, "modified"):
			return "BSD-3-Clause"
		case strings.Contains(l, "2") || strings.Contains(l, "simplified") || strings.Contains(l, "freebsd"):
			return "BSD-2-Clause"
		}
		return "BSD"
	case wordISC.MatchString(l):
		return "ISC"
	case strings.Contains(l, "cc0") || strings.Contains(l, "creative commons zero"):
		return "CC0-1.0"
	case strings.Contains(l, "unlicense"):
		return "Unlicense"
	case strings.Contains(l, "public domain"):
		return "Public-Domain"
	case strings.Contains(l, "zlib"):
		return "Zlib"
	}
	return ""
}

// licenceTitles are the titles a licence text starts with, and the id each
// gives; a version, where the family has several, is read just after it.
var licenceTitles = []struct {
	title, family, dflt string
}{
	{"gnu affero general public license", "AGPL", "3.0"},
	{"gnu lesser general public license", "LGPL", ""},
	{"gnu library general public license", "LGPL", "2.0"},
	{"gnu general public license", "GPL", ""},
	{"eclipse distribution license", "BSD-3-Clause", "-"},
	{"eclipse public license", "EPL", ""},
	{"mozilla public license", "MPL", ""},
	{"common development and distribution license", "CDDL", "1.0"},
	{"apache license", "Apache", "2.0"},
	{"permission is hereby granted, free of charge", "MIT", "-"},
	{"redistribution and use in source and binary forms", "BSD", "-"},
	{"permission to use, copy, modify, and/or distribute this software for any purpose", "ISC", "-"},
	{"this is free and unencumbered software released into the public domain", "Unlicense", "-"},
}

var spaces = regexp.MustCompile(`\s+`)

// RecogniseLicenceText names the licence a bundled licence text holds, by the
// earliest title in it, or "" when none is recognised.
func RecogniseLicenceText(text string) string {
	if len(text) > 16<<10 {
		text = text[:16<<10]
	}
	l := spaces.ReplaceAllString(strings.ToLower(text), " ")
	at, pick := -1, -1
	for i, t := range licenceTitles {
		if j := strings.Index(l, t.title); j >= 0 && (at < 0 || j < at) {
			at, pick = j, i
		}
	}
	if pick < 0 {
		return ""
	}
	t := licenceTitles[pick]
	after := l[at+len(t.title):]
	if len(after) > 40 {
		after = after[:40]
	}
	switch t.family {
	case "BSD":
		if strings.Contains(l[at:], "neither the name") {
			return "BSD-3-Clause"
		}
		return "BSD-2-Clause"
	case "GPL":
		if strings.Contains(l, "classpath exception") {
			return "GPL-2.0-with-classpath-exception"
		}
		// "version 2 of the GNU General Public License": the version can
		// come before the title.
		v := verOf(after, "")
		if v == "" {
			before := l[max(0, at-40):at]
			v = verOf(before, "")
		}
		return versioned("GPL", v)
	}
	if t.dflt == "-" {
		return t.family
	}
	return versioned(t.family, verOf(after, t.dflt))
}
