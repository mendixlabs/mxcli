// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"fmt"
	"math/rand"
	"testing"
)

// lcsBenchLists returns two key lists of n entries, the second a perturbed copy
// of the first (deletions, insertions and swaps), with a position list for each,
// as alignSlices passes them.
func lcsBenchLists(n int) (a, b, pa, pb []string) {
	r := rand.New(rand.NewSource(1))
	a = make([]string, n)
	pa = make([]string, n)
	for i := range a {
		a[i] = fmt.Sprintf("k%d", i)
		pa[i] = fmt.Sprintf("p%d", i)
	}
	for i := range a {
		switch r.Intn(10) {
		case 0: // dropped
		case 1: // a new key before it
			b = append(b, fmt.Sprintf("new%d", i), a[i])
			pb = append(pb, "", pa[i])
		default:
			b = append(b, a[i])
			pb = append(pb, pa[i])
		}
	}
	for i := 0; i+1 < len(b); i += 7 { // a few swaps
		b[i], b[i+1] = b[i+1], b[i]
		pb[i], pb[i+1] = pb[i+1], pb[i]
	}
	return
}

// BenchmarkLCSPairsPlaced compares the flat table with the previous
// implementation (rows of ints, kept in lcs_table_test.go) in the same binary.
func BenchmarkLCSPairsPlaced(b *testing.B) {
	for _, n := range []int{64, 256, 1024} {
		la, lb, pa, pb := lcsBenchLists(n)
		b.Run(fmt.Sprintf("n=%d/rows_of_ints", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = lcsPairsPlacedWithRowsOfInts(la, lb, pa, pb)
			}
		})
		b.Run(fmt.Sprintf("n=%d/flat", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = lcsPairsPlaced(la, lb, pa, pb)
			}
		})
	}
}
