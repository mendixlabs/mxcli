// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"strings"
	"testing"
)

// ako/mxcli#2887: a declared licence — a pom.xml name, a Bundle-License URL
// or SPDX id — is read as an SPDX id. The cases are the values real jars
// declare (commons-io, slf4j, logback, iText, MariaDB, H2 on Maven Central).
func TestParseLicences(t *testing.T) {
	cases := map[string]string{
		"https://www.apache.org/licenses/LICENSE-2.0.txt":    "Apache-2.0",
		"The Apache Software License, Version 2.0":           "Apache-2.0",
		"Apache License, Version 2.0":                        "Apache-2.0",
		"http://www.opensource.org/licenses/mit-license.php": "MIT",
		"MIT License": "MIT",
		"http://www.eclipse.org/legal/epl-v10.html, http://www.gnu.org/licenses/old-licenses/lgpl-2.1.html": "EPL-1.0, LGPL-2.1",
		"http://www.fsf.org/licensing/licenses/agpl-3.0.html":                                               "AGPL-3.0",
		"GNU Affero General Public License v3":                                                              "AGPL-3.0",
		`"LGPL-2.1"`:                                                                                        "LGPL-2.1",
		"GNU Lesser General Public License, version 3":                                                      "LGPL-3.0",
		"GPL2 w/ CPE": "GPL-2.0-with-classpath-exception",
		"GNU General Public License, version 2 with the Classpath Exception": "GPL-2.0-with-classpath-exception",
		"The GNU General Public License, v2":                                 "GPL-2.0",
		"Eclipse Public License - v 2.0":                                     "EPL-2.0",
		"Eclipse Distribution License - v 1.0":                               "BSD-3-Clause",
		"MPL 2.0":                                                            "MPL-2.0",
		"CDDL + GPLv2 with classpath exception":                              "CDDL-1.0, GPL-2.0-with-classpath-exception",
		"The BSD 3-Clause License":                                           "BSD-3-Clause",
		"Bouncy Castle Licence":                                              "MIT",
		"Public Domain":                                                      "Public-Domain",
		`https://opensource.org/licenses/Apache-2.0;description="Apache License, Version 2.0"`: "Apache-2.0",
		`https://example.com/terms;description="MIT License"`:                                  "MIT",
		"https://h2database.com/html/license.html":                                             "",
		"Proprietary": "",
		// "mit" inside another word is not MIT.
		"Limited use, submit changes": "",
	}
	for in, want := range cases {
		if got := strings.Join(ParseLicences(in), ", "); got != want {
			t.Errorf("ParseLicences(%q) = %q, want %q", in, got, want)
		}
	}
}

// A licence text is recognised by the title it starts with; the earliest
// title wins, so a GPL-2.0 text that quotes the LGPL is still the GPL.
func TestRecogniseLicenceText(t *testing.T) {
	cases := map[string]string{
		"\n                                 Apache License\n                           Version 2.0, January 2004\n":                                      "Apache-2.0",
		"JUnit\n\nEclipse Public License - v 1.0\n\nTHE ACCOMPANYING PROGRAM":                                                                            "EPL-1.0",
		"Copyright (c) 2004-2022 QOS.ch Sarl\nAll rights reserved.\n\nPermission is hereby granted, free of charge, to any person":                       "MIT",
		"This software is released under version 2 of the GNU General Public License (GPLv2), as set forth below. ... GNU Lesser General Public License": "GPL-2.0",
		"released under version 2 of the GNU General Public License, as set forth below":                                                                 "GPL-2.0",
		"GNU AFFERO GENERAL PUBLIC LICENSE\nVersion 3, 19 November 2007":                                                                                 "AGPL-3.0",
		"GNU LESSER GENERAL PUBLIC LICENSE\nVersion 2.1, February 1999":                                                                                  "LGPL-2.1",
		"Redistribution and use in source and binary forms, with or without modification... Neither the name of":                                         "BSD-3-Clause",
		"Redistribution and use in source and binary forms, with or without modification, are permitted":                                                 "BSD-2-Clause",
		"Mozilla Public License Version 2.0\n==================================":                                                                         "MPL-2.0",
		"Some vendor terms. All rights reserved.":                                                                                                        "",
	}
	for in, want := range cases {
		if got := RecogniseLicenceText(in); got != want {
			t.Errorf("RecogniseLicenceText(%.40q) = %q, want %q", in, got, want)
		}
	}
}

func TestLicenceClass(t *testing.T) {
	for ids, want := range map[string]string{
		"Apache-2.0":                       LicencePermissive,
		"LGPL-2.1":                         LicenceWeakCopyleft,
		"GPL-2.0-with-classpath-exception": LicenceWeakCopyleft,
		"GPL-2.0":                          LicenceStrongCopyleft,
		"AGPL-3.0":                         LicenceStrongCopyleft,
		// A choice of licences: the most permissive one counts.
		"EPL-1.0,LGPL-2.1": LicenceWeakCopyleft,
		"GPL-2.0,MIT":      LicencePermissive,
		"":                 LicenceUnknown,
	} {
		var l []string
		if ids != "" {
			l = strings.Split(ids, ",")
		}
		if got := LicenceClass(l); got != want {
			t.Errorf("LicenceClass(%v) = %q, want %q", l, got, want)
		}
	}
}

func TestDependenciesLicences(t *testing.T) {
	d := DependencyData{MendixVersion: "10.24.3", Line: "LTS", LineName: "10.24", VulnChecked: true, MarketplaceChecked: true, LicencesRead: true,
		Libraries: []DepLibrary{
			{File: "userlib/itextpdf-5.5.13.3.jar", Group: "com.itextpdf", Name: "itextpdf", Version: "5.5.13.3", Checked: true,
				Licences: []string{"AGPL-3.0"}, LicenceDeclared: "GNU Affero General Public License v3", LicenceFrom: "pom.xml"},
			{File: "userlib/logback-classic-1.2.13.jar", Group: "ch.qos.logback", Name: "logback-classic", Version: "1.2.13", Checked: true,
				Licences: []string{"EPL-1.0", "LGPL-2.1"}, LicenceFrom: "manifest"},
			{File: "userlib/guava.jar", Group: "com.google.guava", Name: "guava", Version: "33.0.0-jre", Checked: true,
				Licences: []string{"Apache-2.0"}, LicenceFrom: "manifest"},
			{File: "userlib/h2-2.2.224.jar", Group: "com.h2database", Name: "h2", Version: "2.2.224", Checked: true,
				LicenceDeclared: "https://h2database.com/html/license.html", LicenceFrom: "manifest"},
			{File: "userlib/hibernate-core-5.6.15.Final.jar", Name: "hibernate-core", Version: "5.6.15.Final", Checked: true},
		}}
	md := renderDeps(t, d, nil)
	mustContain(t, md,
		"| licences to review | 3 — 1 strong copyleft, 2 unknown |",
		"strong copyleft: `com.itextpdf:itextpdf:5.5.13.3` (AGPL-3.0)",
		"AGPL-3.0 (strong copyleft, from pom.xml)",
		"EPL-1.0 or LGPL-2.1 (weak copyleft, from manifest)",
		"Apache-2.0 (permissive, from manifest)",
		"unknown: declares https://h2database.com/html/license.html",
		"unknown: the jar declares none",
	)
	// A reviewed licence no longer counts.
	md = renderDeps(t, d, &Annotations{Items: map[string]Note{
		"licence:com.itextpdf:itextpdf": {Status: "accepted", Note: "commercial iText licence bought"},
	}})
	mustContain(t, md, "| licences to review | 2 — 0 strong copyleft, 2 unknown |", "accepted: commercial iText licence bought")

	// A report collected before licences were read says so, and counts none.
	d.LicencesRead = false
	md = renderDeps(t, d, nil)
	mustContain(t, md, "| licences to review | — — not read |", "Licences were not read")
	if strings.Contains(md, "unknown: the jar declares none") {
		t.Error("an unread licence must not show as unknown")
	}
}
