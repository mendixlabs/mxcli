// SPDX-License-Identifier: Apache-2.0

package mpr

// Read bases: what the optimistic unit write (writer_optimistic.go) compares the
// stored unit with.
//
// A write is built from the bytes the writer read, so it is only safe over a unit
// that still has those bytes. The reader therefore remembers, for each unit, the
// ContentsHash of the bytes it FIRST returned for it since it last looked at the
// disk, and a write of its own moves that hash to the one it wrote. The first
// read counts, not the latest: a statement reads the unit again just before it
// writes (reconciliation does), and basing the comparison on that read would
// shrink the protected window to nothing.
//
// The hash is computed from the bytes returned, not copied from the Unit row, so
// it describes exactly what the writer saw. The row and the file disagreeing (a
// crash between the two halves of a write, a git checkout of one file) therefore
// shows up as a conflict instead of passing unnoticed.
//
// Everything here is a no-op until trackReadBases(true), which only
// Writer.SetOptimisticUnitWrites does: a reader that is not asked to track pays
// one atomic load per unit read.

// trackReadBases turns the recording of read bases on or off. Turning it off
// forgets them.
func (r *Reader) trackReadBases(on bool) {
	r.readBasesOn.Store(on)
	if !on {
		r.contentMu.Lock()
		r.readBases = nil
		r.contentMu.Unlock()
	}
}

// noteRead records the hash of the first bytes returned for unitUUID (the key
// readMprContents uses) since the last drop.
func (r *Reader) noteRead(unitUUID string, data []byte) {
	if !r.readBasesOn.Load() {
		return
	}
	r.contentMu.Lock()
	_, seen := r.readBases[unitUUID]
	r.contentMu.Unlock()
	if seen {
		return
	}
	hash := contentsHash(data) // outside the lock: it is the expensive part
	r.contentMu.Lock()
	if r.readBases == nil {
		r.readBases = make(map[string]string)
	}
	if _, seen := r.readBases[unitUUID]; !seen {
		r.readBases[unitUUID] = hash
	}
	r.contentMu.Unlock()
}

// readBase is the hash the unit's bytes had when this reader first returned
// them, and whether there is one.
func (r *Reader) readBase(unitUUID string) (string, bool) {
	r.contentMu.Lock()
	defer r.contentMu.Unlock()
	h, ok := r.readBases[unitUUID]
	return h, ok
}

// setReadBase makes hash the base of a unit this reader's writer has just
// written: a later write of it by the same session is not in conflict with the
// first.
func (r *Reader) setReadBase(unitUUID, hash string) {
	if !r.readBasesOn.Load() {
		return
	}
	r.contentMu.Lock()
	if r.readBases == nil {
		r.readBases = make(map[string]string)
	}
	r.readBases[unitUUID] = hash
	r.contentMu.Unlock()
}

// forgetReadBase drops the base of a unit that is gone.
func (r *Reader) forgetReadBase(unitUUID string) {
	if !r.readBasesOn.Load() {
		return
	}
	r.contentMu.Lock()
	delete(r.readBases, unitUUID)
	r.contentMu.Unlock()
}

// dropReadBases forgets the bases of what this reader reads again from the disk.
// Called when the reader drops its views of the disk (dropDiskViews): what it
// reads next is read afresh, and is what later writes are built from.
//
// A unit whose bytes are held in memory (the overlay: a deferred run of writes, an
// import buffer) keeps its base. Its next write is built on what was read before
// the hold, not on what the disk has now, and the reads that follow are served
// from the held bytes and never record another base; dropping it would let the
// flush take the disk's current hash as the base of bytes built on an older one,
// and write over whatever another writer saved in between.
func (r *Reader) dropReadBases() {
	r.contentMu.Lock()
	defer r.contentMu.Unlock()
	var kept map[string]string
	for id := range r.overlay {
		if h, ok := r.readBases[id]; ok {
			if kept == nil {
				kept = make(map[string]string)
			}
			kept[id] = h
		}
	}
	r.readBases = kept
}
