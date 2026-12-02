// SPDX-License-Identifier: Apache-2.0

package mpr

import (
	"path/filepath"
	"strconv"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Cost of optimistic unit writes per unit write: one writer on a copy of
// testdata/pedapp rewrites the same unit with a changing marker field, with the
// option off and on.
//
// Run: go test ./modelsdk/mpr -run '^$' -bench BenchmarkUnitWrite -benchtime 300x -count 3

func BenchmarkUnitWrite(b *testing.B) {
	for _, mode := range []string{"off", "optimistic"} {
		b.Run(mode, func(b *testing.B) {
			root := b.TempDir()
			copyTree(b, filepath.Join("..", "..", "testdata", "pedapp"), root)
			project := filepath.Join(root, "PedApp.mpr")
			unit := raceUnit(b, project)
			w, err := NewWriter(project)
			if err != nil {
				b.Fatal(err)
			}
			defer w.Close()
			w.SetOptimisticUnitWrites(mode == "optimistic")
			if err := w.reader.buildUnitCache(); err != nil {
				b.Fatal(err)
			}
			raw, err := w.reader.GetRawUnitBytes(unit)
			if err != nil {
				b.Fatal(err)
			}
			var doc bson.D
			if err := bson.Unmarshal(raw, &doc); err != nil {
				b.Fatal(err)
			}
			doc = append(doc, bson.E{Key: "ZzMarker", Value: "0"})
			last := len(doc) - 1
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				doc[last].Value = strconv.Itoa(i + 1)
				out, err := bson.Marshal(doc)
				if err != nil {
					b.Fatal(err)
				}
				if err := w.UpdateRawUnit(unit, out); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
