// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"math/rand"
	"reflect"
	"testing"
)

// lcsPairsPlacedWithRowsOfInts is lcsPairsPlaced as it was, with a table of rows
// of ints.
func lcsPairsPlacedWithRowsOfInts(a, b, pa, pb []string) [][2]int {
	n, m := len(a), len(b)
	score := func(i, j int) int {
		if a[i] != b[j] {
			return -1
		}
		if pa != nil && pb != nil && pa[i] != "" && pa[i] == pb[j] {
			return 12
		}
		return 2
	}
	table := make([][]int, n+1)
	for i := range table {
		table[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			best := table[i+1][j]
			if table[i][j+1] > best {
				best = table[i][j+1]
			}
			if w := score(i, j); w > 0 && w+table[i+1][j+1] > best {
				best = w + table[i+1][j+1]
			}
			table[i][j] = best
		}
	}
	var out [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case score(i, j) > 0 && table[i][j] == score(i, j)+table[i+1][j+1]:
			out = append(out, [2]int{i, j})
			i, j = i+1, j+1
		case table[i+1][j] >= table[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

func TestLCSPairsPlaced_FlatTableGivesTheSamePairs(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	keys := []string{"a", "b", "c", "d", "e"}
	places := []string{"", "", "1;1", "2;2", "3;3"}
	pick := func(n int, from []string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = from[r.Intn(len(from))]
		}
		return out
	}
	for round := 0; round < 3000; round++ {
		n, m := r.Intn(40), r.Intn(40)
		a, b := pick(n, keys), pick(m, keys)
		var pa, pb []string
		if round%2 == 0 {
			pa, pb = pick(n, places), pick(m, places)
		}
		got, want := lcsPairsPlaced(a, b, pa, pb), lcsPairsPlacedWithRowsOfInts(a, b, pa, pb)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("round %d: %v, was %v\na=%v\nb=%v", round, got, want, a, b)
		}
	}
	// The longest list alignSlices hands over.
	a, b := pick(1024, keys), pick(1024, keys)
	if !reflect.DeepEqual(lcsPairsPlaced(a, b, nil, nil), lcsPairsPlacedWithRowsOfInts(a, b, nil, nil)) {
		t.Fatal("1024 entries: different pairs")
	}
}
