// SPDX-License-Identifier: Apache-2.0

package mpr

// UnitStamp is what is known of a unit without opening its file.
type UnitStamp struct {
	// Name is the unit's top-level Name property ("" when it has none).
	Name string
	// ContentsHash is the Unit table's ContentsHash of the unit: base64 of the
	// SHA-256 of its contents, as Studio Pro and the writer compute it. "" when
	// the row has none.
	ContentsHash string
}

// UnitStamps returns the name and ContentsHash of every unit of an MPR v2
// project by unit ID, from the Unit table and the type index, so a caller that
// only needs to know which units changed between two moments reads the files
// of those alone. A unit the index has not seen is opened, as for any listing.
//
// A project that is not MPR v2 holds its units in the .mpr and has no stamps:
// the result is nil, and the caller reads the units it needs. Units a listing
// adds from packages are not stamped either.
func (r *Reader) UnitStamps() (map[string]UnitStamp, error) {
	if r.version != MPRVersionV2 {
		return nil, nil
	}
	if !r.unitCacheValid {
		if err := r.buildUnitCache(); err != nil {
			return nil, err
		}
	}
	r.contentMu.Lock()
	rowHashes := r.rowHashes
	out := make(map[string]UnitStamp, len(r.unitCache))
	for _, cu := range r.unitCache {
		out[cu.ID] = UnitStamp{Name: cu.Name, ContentsHash: rowHashes[cu.ID]}
	}
	r.contentMu.Unlock()
	return out, nil
}
