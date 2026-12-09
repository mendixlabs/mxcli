// SPDX-License-Identifier: Apache-2.0

package canon_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mendixlabs/mxcli/modelsdk/canon"
	"github.com/mendixlabs/mxcli/modelsdk/version"
)

// The units below are two real units of testdata/pedapp, so the benchmarks run
// on a plain checkout. Only the exported entry points that a unit write goes
// through are used, so the same file compiles before and after a change to
// their internals.
var benchUnits = []struct {
	name string
	path string
}{
	{"large_3.3MB", "5a/bf/5abf0349-6a76-4f18-bd92-a1f9f3fb452e.mxunit"},
	{"medium_444KB", "d9/7b/d97b8d49-10b3-48d1-996d-e618fe197095.mxunit"},
}

func benchUnit(b *testing.B, rel string) []byte {
	b.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pedapp", "mprcontents", filepath.FromSlash(rel)))
	if err != nil {
		b.Skipf("unit not available: %v", err)
	}
	return raw
}

func benchEachUnit(b *testing.B, fn func(b *testing.B, raw []byte)) {
	for _, u := range benchUnits {
		raw := benchUnit(b, u.path)
		b.Run(u.name, func(b *testing.B) {
			b.SetBytes(int64(len(raw)))
			b.ReportAllocs()
			b.ResetTimer()
			fn(b, raw)
		})
	}
}

func BenchmarkBareAttributeRefs(b *testing.B) {
	benchEachUnit(b, func(b *testing.B, raw []byte) {
		for i := 0; i < b.N; i++ {
			_ = canon.BareAttributeRefs(raw)
		}
	})
}

func BenchmarkDigest(b *testing.B) {
	benchEachUnit(b, func(b *testing.B, raw []byte) {
		for i := 0; i < b.N; i++ {
			if _, err := canon.Digest(raw); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkStripUndeclaredProperties(b *testing.B) {
	pv := version.Parse("11.6.8")
	benchEachUnit(b, func(b *testing.B, raw []byte) {
		for i := 0; i < b.N; i++ {
			if _, err := canon.StripUndeclaredProperties(raw, &pv); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkReconcile is the whole canonicalisation of a unit against the copy
// that is stored, with the three ownership options the writer uses.
func BenchmarkReconcile(b *testing.B) {
	opts := []canon.Option{canon.ContentsOwnElementIDs(), canon.ContentsOwnTranslations(), canon.ContentsOwnStorageGUIDs()}
	benchEachUnit(b, func(b *testing.B, raw []byte) {
		for i := 0; i < b.N; i++ {
			_, _ = canon.Reconcile(raw, raw, opts...)
		}
	})
}
