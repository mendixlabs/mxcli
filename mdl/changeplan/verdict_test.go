// SPDX-License-Identifier: Apache-2.0

package changeplan

import "testing"

func TestDecideExhaustive(t *testing.T) {
	// Every pattern of equality among (before, after, current): the 5 set
	// partitions of three items. Values are drawn so only equality differs.
	cases := []struct {
		name                   string
		before, after, current string
		want                   Verdict
	}{
		{"all different", "B", "A", "X", Stale},
		{"current==before", "B", "A", "B", OK},
		{"current==after", "B", "A", "A", AlreadyApplied},
		{"before==after, current differs (no-op plan, document moved)", "B", "B", "X", Stale},
		{"all equal (plan changes nothing)", "B", "B", "B", AlreadyApplied},
	}
	for _, c := range cases {
		if got := Decide(c.before, c.after, c.current); got != c.want {
			t.Errorf("%s: Decide(%q,%q,%q) = %v, want %v", c.name, c.before, c.after, c.current, got, c.want)
		}
	}
}

func TestDecideAllPairings(t *testing.T) {
	// Brute force over a 3-symbol alphabet: 27 triples cover all 5 partitions.
	syms := []string{"a", "b", "c"}
	for _, b := range syms {
		for _, a := range syms {
			for _, c := range syms {
				want := Stale
				switch {
				case c == a:
					want = AlreadyApplied
				case c == b:
					want = OK
				}
				if got := Decide(b, a, c); got != want {
					t.Errorf("Decide(%s,%s,%s) = %v, want %v", b, a, c, got, want)
				}
			}
		}
	}
}

func TestVerdictString(t *testing.T) {
	for v, s := range map[Verdict]string{OK: "ok", AlreadyApplied: "already applied", Stale: "stale", Verdict(9): "unknown"} {
		if v.String() != s {
			t.Errorf("%d: %q != %q", v, v.String(), s)
		}
	}
}
