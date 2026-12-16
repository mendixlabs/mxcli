// SPDX-License-Identifier: Apache-2.0

package mpr

import "errors"

// UnitStamp is what the .mpr knows about a unit without its bytes: its place
// in the project tree, its $Type and Name, and the ContentsHash of its row.
//
// Two stamps with the same non-empty Hash describe the same bytes, so a caller
// comparing two states of a project reads only the units whose hash differs
// (ako/mxcli#2757: `diff` read every unit twice to find the few a script wrote).
type UnitStamp struct {
	ID              string
	ContainerID     string
	ContainmentName string
	Type            string
	Name            string
	// Hash is the row's ContentsHash. It is "" where no row hash describes
	// the unit's bytes: a packaged unit, a unit held in memory, a row without
	// one. Such a unit has to be compared by its bytes.
	Hash string
}

// ErrNoUnitStamps is UnitStamps on MPR v1, whose units live in the .mpr itself:
// reading their bytes is what reading their rows is, so there is nothing to save.
var ErrNoUnitStamps = errors.New("unit stamps need an MPR v2 project")

// UnitStamps lists a stamp for every unit of an MPR v2 project, in no
// particular order. With a warm unit index it opens no unit file; Type and
// Name come from the index, which is keyed on the same hash.
func (r *Reader) UnitStamps() ([]UnitStamp, error) {
	if r.version != MPRVersionV2 {
		return nil, ErrNoUnitStamps
	}
	if !r.unitCacheValid {
		if err := r.buildUnitCache(); err != nil {
			return nil, err
		}
	}
	r.contentMu.Lock()
	rowHashes := r.rowHashes
	r.contentMu.Unlock()
	out := make([]UnitStamp, 0, len(r.unitCache))
	for _, cu := range r.unitCache {
		s := UnitStamp{ID: cu.ID, ContainerID: cu.ContainerID, ContainmentName: cu.ContainmentName, Type: cu.Type, Name: cu.Name}
		if _, held := r.overlaid(cu.ID); !held {
			s.Hash = rowHashes[cu.ID]
		}
		out = append(out, s)
	}
	for _, u := range r.packagedUnitsOf("", "", nil) {
		e := unitIndexEntryOf(u.Contents)
		out = append(out, UnitStamp{ID: u.ID, ContainerID: u.ContainerID, ContainmentName: u.ContainmentName, Type: u.Type, Name: e.Name})
	}
	return out, nil
}
