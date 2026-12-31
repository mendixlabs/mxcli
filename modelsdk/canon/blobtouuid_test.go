// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"encoding/hex"
	"fmt"
	"math/rand"
	"testing"
)

func blobToUUIDOld(b []byte) string {
	if len(b) != 16 {
		return hex.EncodeToString(b)
	}
	return fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x",
		b[3], b[2], b[1], b[0],
		b[5], b[4],
		b[7], b[6],
		b[8], b[9],
		b[10], b[11], b[12], b[13], b[14], b[15])
}

func TestBlobToUUID_SameAsTheFormattedRendering(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		b := make([]byte, 16)
		r.Read(b)
		if got, want := blobToUUID(b), blobToUUIDOld(b); got != want {
			t.Fatalf("%x: got %s want %s", b, got, want)
		}
	}
	for _, n := range []int{0, 1, 15, 17, 32} {
		b := make([]byte, n)
		r.Read(b)
		if got, want := blobToUUID(b), blobToUUIDOld(b); got != want {
			t.Fatalf("len %d: got %s want %s", n, got, want)
		}
	}
	// the extremes
	for _, fill := range []byte{0x00, 0xff, 0x0f, 0xf0} {
		b := make([]byte, 16)
		for i := range b {
			b[i] = fill
		}
		if got, want := blobToUUID(b), blobToUUIDOld(b); got != want {
			t.Fatalf("fill %x: got %s want %s", fill, got, want)
		}
	}
}

func BenchmarkBlobToUUID(b *testing.B) {
	raw := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	b.Run("old", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = blobToUUIDOld(raw)
		}
	})
	b.Run("new", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = blobToUUID(raw)
		}
	})
}
