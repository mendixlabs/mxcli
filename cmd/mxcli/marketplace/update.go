// SPDX-License-Identifier: Apache-2.0

package marketplace

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	modelsdk "github.com/mendixlabs/mxcli"
	"github.com/mendixlabs/mxcli/internal/zipentry"
	"github.com/mendixlabs/mxcli/mdl/backend"
	"github.com/mendixlabs/mxcli/modelsdk/mpr"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// SaveEdits writes each locally modified element's current definition to dir as
// re-executable MDL, and returns the files written.
//
// This is what makes `--force` recoverable: the update discards local edits, so
// parking them first turns "your work is gone" into "replay these and review the
// result". The text is the same DESCRIBE output the comparison ran on, which
// re-executes — an entity comes back as `create or modify persistent entity ...`
// with its access rules, and `mxcli check` accepts it.
//
// Two limits are inherent and are the caller's to communicate:
//
//   - `create or modify` MERGES. An edit that *removed* something — a deleted
//     attribute, a tightened grant — is not in this text, because the text is
//     the resulting state rather than a diff. Additions and changes replay;
//     removals do not.
//   - An element that could not be described has nothing to save. Those are
//     reported rather than skipped, because "no file written" and "nothing was
//     changed here" must not look the same.
func SaveEdits(dir string, rep *Report) (written []string, unsaved []string, err error) {
	var wanted []Finding
	for _, f := range rep.Findings {
		switch f.Verdict {
		case Modified, OnlyInstalled:
			// An element whose DESCRIBE carries no replayable content must not be
			// written out as something to replay. Saving `create or modify snippet
			// X (Folder: 'Web') { }` and replaying it EMPTIES the snippet — the
			// file reads as a rescue and is a deletion (FINDINGS §16). Modified
			// findings are already filtered by Compare; OnlyInstalled ones reach
			// here unchecked, so the same rule is applied to both.
			if ok, why := (Element{MDL: f.InstalledMDL}).Conclusive(); !ok {
				unsaved = append(unsaved, fmt.Sprintf("%s (%s)", f.Key, why))
				continue
			}
			wanted = append(wanted, f)
		case Unknown:
			unsaved = append(unsaved, fmt.Sprintf("%s (%s)", f.Key, f.Reason))
		}
	}
	// Associations other modules own that reach into this one. They are not
	// edits to the module, but the update deletes them (Snapshot.Dependents),
	// so they are saved by the same rules as an edit.
	var dependents []Element
	for _, d := range rep.Dependents {
		if ok, why := d.Conclusive(); !ok {
			unsaved = append(unsaved, fmt.Sprintf("%s (%s)", d.Key, why))
			continue
		}
		dependents = append(dependents, d)
	}
	if len(wanted) == 0 && len(dependents) == 0 {
		return nil, unsaved, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, unsaved, fmt.Errorf("create %s: %w", dir, err)
	}

	for _, f := range wanted {
		body := replayable(f.InstalledMDL)
		if strings.TrimSpace(body) == "" {
			unsaved = append(unsaved, f.Key.String()+" (no re-executable definition)")
			continue
		}
		name := filepath.Join(dir, safeFileName(f.Key)+".mdl")
		header := fmt.Sprintf("-- %s, as it stands in your project before the update.\n"+
			"-- Replay with: mxcli exec %s -p <project.mpr>\n"+
			"-- Note: this is the element's resulting state, not a diff — an edit that\n"+
			"-- REMOVED something will not be restored by replaying it.\n\n", f.Key, name)
		if err := os.WriteFile(name, []byte(header+body+"\n"), 0o644); err != nil {
			return written, unsaved, fmt.Errorf("write %s: %w", name, err)
		}
		written = append(written, name)
	}

	for _, d := range dependents {
		body := replayable(d.MDL)
		if strings.TrimSpace(body) == "" {
			unsaved = append(unsaved, d.Key.String()+" (no re-executable definition)")
			continue
		}
		// The key is qualified (Module.Name); "association-Module_Name.mdl"
		// keeps the owning module in the file name without a second dot.
		name := filepath.Join(dir, safeFileName(ElementKey{
			Type: d.Key.Type, Name: strings.ReplaceAll(d.Key.Name, ".", "_")})+".mdl")
		header := fmt.Sprintf("-- %s, as it stands in your project before the update.\n"+
			"-- It belongs to another module, but reaches into %s, and replacing %s\n"+
			"-- removes it along with the entity it points at.\n"+
			"-- Replay with: mxcli exec %s -p <project.mpr>\n"+
			"-- Note: replaying creates it anew, with a new GUID. The runtime keys stored\n"+
			"-- data on an element's GUID, so do not count on its existing links surviving.\n\n",
			d.Key, rep.Module, rep.Module, name)
		if err := os.WriteFile(name, []byte(header+body+"\n"), 0o644); err != nil {
			return written, unsaved, fmt.Errorf("write %s: %w", name, err)
		}
		written = append(written, name)
	}
	return written, unsaved, nil
}

// trailingSeparator matches the lone "/" the executor prints after DESCRIBE
// output. It is harmless in a comparison, where both sides carry it, but it is
// noise in a file a user is meant to replay.
var trailingSeparator = regexp.MustCompile(`(?m)^\s*/\s*$`)

func replayable(mdl string) string {
	return strings.TrimSpace(trailingSeparator.ReplaceAllString(mdl, ""))
}

// safeFileName turns an element key into something usable on disk.
func safeFileName(k ElementKey) string {
	s := strings.ToLower(k.Type) + "-" + k.Name
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, s)
}

// UpdateResult is what an update did.
type UpdateResult struct {
	Module         string
	FromVersion    string
	ToVersion      string
	UnitsCopied    int
	IdentitiesKept int
	IdentitiesLost []string
	GrantsRestored int
	GrantsDropped  []string
	// RulesReconciled counts the entity access rules the update had to bring
	// back into sync with the domain model after copying the module in, and
	// SecurityErr records why that could not be done when it failed.
	RulesReconciled int
	SecurityErr     error
	FilesInstalled  []string
	// FilesSkipped records bundled files that were deliberately not installed:
	// a widget older than the copy the project already has, or the unpacked twin
	// of a widget the package also ships as a .mpk. Reported rather than silent —
	// "the package wanted a different version" is the fact that was missing.
	FilesSkipped    []SkippedFile
	ForcedOverEdits []string
	// DependentsRemoved names the associations other modules owned that reached
	// into this one, which the update deleted along with the entities they
	// pointed at (mendixlabs/mxcli#1502). Filled by the caller from the drift
	// report; empty when no baseline was compared.
	DependentsRemoved []string
}

// SkippedFile is one bundled file InstallPackageFiles chose not to write.
type SkippedFile struct {
	Path    string
	Reason  string
	Kept    string // version left in place, for a version skip
	Offered string // version the package carried
	// StyledBy is set when the widget was held back because the module that
	// styles it is older (ako/mxcli#2537): "DataWidgets 3.5.0".
	StyledBy string
}

// PerformUpdate replaces an installed module with the copy in referenceMpr,
// preserving the two things that do not survive a plain replace: the `GUID`s the
// database keys on (§8) and the user-role grants of the module's roles.
//
// The order is not arbitrary. Identities and grants are read *before* the module
// is removed, because removing it destroys both. The module is then dropped
// through mxcli's own DROP MODULE so project references are unpicked cleanly,
// the replacement is copied in with mxcli's writer (never `mx module-import`,
// which would rewrite an MPR v2 project as v1), and only then are identity and
// access put back.
//
// The package's bundled files are extracted before any of that, all or nothing,
// into a staging folder, so a failed extraction leaves the old version whole
// (ako/mxcli#641); they move into place after the drop (ako/mxcli#3311). A
// failure after the drop leaves the project in a broken state. The caller must
// work on a copy, or hold a backup: the model change does not roll back.
func PerformUpdate(mprPath, referenceMpr, targetMpk, moduleName, fromVersion, toVersion, toVersionID string,
	newBackend func() backend.FullBackend) (*UpdateResult, error) {

	// Studio Pro holding the project refuses every write; asked here, it is
	// one refusal and an untouched project, not hundreds of refused writes
	// and a "mid-update" warning (ako/mxcli#2366).
	if err := mpr.CheckStudioProOpen(mprPath); err != nil {
		return nil, fmt.Errorf("%w; %w", err, ErrUpdateNotStarted)
	}

	// Everything below the drop is only worth starting if it can finish. The
	// inputs it reads after the drop are checked first, so a missing or
	// unreadable one stops the update with the project untouched rather than
	// half-way, without the module it was updating (ako/mxcli#1934).
	if err := preflightUpdate(referenceMpr, targetMpk, moduleName); err != nil {
		return nil, fmt.Errorf("%w; %w", err, ErrUpdateNotStarted)
	}

	// The bundled files are extracted first, into a staging folder, and the
	// model change is the commit point: an extraction that fails leaves every
	// file as it was and the model not yet touched, so the project still has
	// the old version, whole (ako/mxcli#641). Done after the old order — model,
	// then files — a refused entry or a full disk left the new module in the
	// model with none of its Java or theme files, which mx check and a build
	// both accept. They move into place only after the drop, which removes the
	// module's source folders: written there before it, they were deleted
	// (ako/mxcli#3311).
	staged, skippedFiles, err := stagePackageFiles(targetMpk, filepath.Dir(mprPath))
	if err != nil {
		return nil, fmt.Errorf("install the new version's bundled files: %w; %w", err, ErrUpdateNotStarted)
	}
	committed := false
	defer func() {
		if !committed {
			staged.discard()
		}
	}()

	ids, err := CaptureIdentities(mprPath, moduleName)
	if err != nil {
		return nil, fmt.Errorf("record the identities the database keys on: %w; %w", err, ErrUpdateNotStarted)
	}
	grants, err := CaptureRoleGrants(mprPath, moduleName)
	if err != nil {
		return nil, fmt.Errorf("record role grants: %w; %w", err, ErrUpdateNotStarted)
	}

	if err := execStatements(mprPath, "drop module "+moduleName+";", newBackend); err != nil {
		return nil, fmt.Errorf("remove the installed module: %w", err)
	}
	committed = true
	if err := staged.commit(); err != nil {
		return nil, fmt.Errorf("move the new version's bundled files into place (the project no longer has the module): %w", err)
	}
	files := staged.written()

	copied, err := TransplantModule(referenceMpr, mprPath, moduleName)
	if err != nil {
		return nil, fmt.Errorf("copy in the new version (the project no longer has the module): %w", err)
	}

	applied, missing, err := ApplyIdentities(mprPath, moduleName, ids)
	if err != nil {
		return nil, fmt.Errorf("restore identities (the project's data mapping is at risk): %w", err)
	}
	restored, dropped, err := RestoreRoleGrants(mprPath, moduleName, grants, newBackend)
	if err != nil {
		return nil, fmt.Errorf("restore role grants: %w", err)
	}
	if err := StampMarketplaceVersion(mprPath, moduleName, toVersion, toVersionID); err != nil {
		return nil, fmt.Errorf("record the installed version: %w", err)
	}

	// The module is in place; its access rules are whatever the package shipped.
	// A failure here is reported rather than returned: the update has already
	// replaced the module, so aborting now would leave the project mid-update
	// over a repair the operator can run themselves.
	reconciled, secErr := ReconcileModuleSecurity(mprPath, moduleName, newBackend)

	return &UpdateResult{
		Module:          moduleName,
		FromVersion:     fromVersion,
		ToVersion:       toVersion,
		UnitsCopied:     copied,
		IdentitiesKept:  applied,
		IdentitiesLost:  missing,
		GrantsRestored:  restored,
		GrantsDropped:   dropped,
		RulesReconciled: reconciled,
		SecurityErr:     secErr,
		FilesInstalled:  files,
		FilesSkipped:    skippedFiles,
	}, nil
}

// ErrUpdateNotStarted marks a PerformUpdate failure that stopped before the
// first write: the project is as it was, so the caller must not tell the user it
// may be mid-update.
var ErrUpdateNotStarted = errors.New("nothing was changed")

// preflightUpdate checks the two inputs PerformUpdate reads after it has
// dropped the installed module: the reference project must open and hold the
// module, and the package its bundled files come from must open.
func preflightUpdate(referenceMpr, targetMpk, moduleName string) error {
	src, err := modelsdk.Open(referenceMpr)
	if err != nil {
		return fmt.Errorf("open the new version's reference project %s: %w", referenceMpr, err)
	}
	defer src.Disconnect()
	units, err := src.ListUnits()
	if err != nil {
		return fmt.Errorf("list the reference project's units: %w", err)
	}
	moduleUnits, err := unitsOfModule(src, units, moduleName)
	if err != nil {
		return err
	}
	if len(moduleUnits) == 0 {
		return fmt.Errorf("the new version's reference project has no module %s", moduleName)
	}
	zr, err := zip.OpenReader(targetMpk)
	if err != nil {
		return fmt.Errorf("open the new version's package %s: %w", filepath.Base(targetMpk), err)
	}
	return zr.Close()
}

// StampMarketplaceVersion records which published version a module now is.
//
// Necessary because the reference project is built with `mx module-import`,
// which stamps the module with the *author's internal* version rather than the
// marketplace release number: importing Administration 4.5.0 leaves
// AppStoreVersion "2.0.1" and an unrelated AppStoreGuid. Transplanting carries
// that stamp across, so without this the project claims a version it does not
// have.
//
// It is not cosmetic. `marketplace diff` and `marketplace update` identify a
// module by its AppStoreGuid — the marketplace *version* UUID — so a wrong stamp
// makes the module unrecognisable to the next update, which then reports that no
// module in the project came from this content.
func StampMarketplaceVersion(mprPath, moduleName, versionNumber, versionID string) error {
	reader, err := modelsdk.Open(mprPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", mprPath, err)
	}
	units, err := reader.ListRawUnitsByType("Projects$ModuleImpl")
	if err != nil {
		reader.Disconnect()
		return fmt.Errorf("read module documents: %w", err)
	}

	var unitID string
	var contents []byte
	for _, u := range units {
		var doc bson.D
		if bson.Unmarshal(u.Contents, &doc) != nil {
			continue
		}
		name, _, _ := nameAndGUID(doc)
		if !strings.EqualFold(name, moduleName) {
			continue
		}
		setStringField(doc, "AppStoreVersion", versionNumber)
		setStringField(doc, "AppStoreGuid", versionID)
		setBoolField(doc, "FromAppStore", true)
		enc, merr := bson.Marshal(doc)
		if merr != nil {
			reader.Disconnect()
			return fmt.Errorf("re-encode module document: %w", merr)
		}
		unitID, contents = string(u.ID), enc
		break
	}
	reader.Disconnect()

	if unitID == "" {
		return fmt.Errorf("module %q not found when stamping its version", moduleName)
	}
	writer, err := modelsdk.OpenForWriting(mprPath)
	if err != nil {
		return fmt.Errorf("open %s for writing: %w", mprPath, err)
	}
	defer writer.Disconnect()
	return writer.UpdateRawUnit(unitID, contents)
}

// setStringField assigns an existing key, and only an existing key. Inventing a
// property Mendix does not store for this version is the failure mode ADR-0005
// warns about: mxbuild tolerates it and Studio Pro refuses to open the document.
func setStringField(doc bson.D, key, value string) {
	for i, e := range doc {
		if e.Key == key {
			doc[i].Value = value
			return
		}
	}
}

func setBoolField(doc bson.D, key string, value bool) {
	for i, e := range doc {
		if e.Key == key {
			doc[i].Value = value
			return
		}
	}
}

// InstallPackageFiles copies every non-model file a package ships into the
// project, and reports what it wrote.
//
// A module is not only its model. The .mpk carries widget binaries under
// widgets/, styling and design-property declarations under themesource/, and
// whatever else the module needs; only project.mpr and package.xml are
// manifest rather than payload. An update that moves the model alone leaves all
// of it at the old version.
//
// Both halves of that were measured on DataWidgets 3.5.0 → 3.11.3, one after the
// other:
//
//   - all ten widget binaries stayed at 3.5.0 while the model said 3.11.3, so
//     the app ran old widget code with new definitions;
//   - and 29 × CE6083 ("design property not supported by your theme") persisted
//     through `mx update-widgets` AND `mx rename-design-properties`, because the
//     properties Gallery wants are declared in the module's *own*
//     themesource/datawidgets/web/design-properties.json, which was still the
//     3.5.0 copy.
//
// The second looked like a cross-module dependency on a newer Atlas. It was not.
// Copying everything the package declares, rather than enumerating the
// directories that seem to matter, is what stops there being a third instance.
//
// "Declares" is package.xml's <files> list, and it is the line between payload
// and the package's own metadata: License.txt, manifest.json, a READMEOSS
// report and "Mendix EULA.docx" sit at the root of published packages, are not
// listed, and landed in the app root as untracked files (mendixlabs/mxcli#1487).
// `mx module-import` writes exactly the listed files and passes over a listed
// one the archive lacks — measured on 11.12.1 — so this does the same.
// The one exception is an add-on module package, modules/<Name>.mxmodule,
// which is installed whether listed or not (ako/mxcli#2205, see addon.go) and,
// like every other written file, replaces the project's copy on update.
//
// Three kinds of entry are deliberately not installed, all measured on real
// packages: one package.xml does not list; a bundled widget older than the copy
// the project already has (it would silently roll the project back, see
// widgetversion.go); and the unpacked twin of a widget the same package also
// ships as a .mpk. All are returned in skipped rather than dropped quietly,
// because "the package wanted a different version" is exactly the thing that
// was invisible before.
func InstallPackageFiles(mpkPath, projectDir string) (written []string, skipped []SkippedFile, err error) {
	pending, skipped, err := decidePackageFiles(mpkPath, projectDir)
	if err != nil {
		return nil, skipped, err
	}
	if err := writePendingFiles(pending); err != nil {
		return nil, skipped, err
	}
	return pendingRels(pending), skipped, nil
}

// pendingRels is the sorted project-relative paths of the files to install.
func pendingRels(pending []pendingFile) []string {
	written := make([]string, 0, len(pending))
	for _, p := range pending {
		written = append(written, p.rel)
	}
	sort.Strings(written)
	return written
}

// decidePackageFiles reads every entry of the package and decides which go
// into the project and which are skipped, without writing anything. A refused
// or unreadable entry fails it with nothing written (#641).
func decidePackageFiles(mpkPath, projectDir string) (pending []pendingFile, skipped []SkippedFile, err error) {
	// Anchor the project first. A relative projectDir ("." from `-p app.mpr`)
	// made filepath.Join drop the dot, so "manifest.json" was compared against
	// the prefix "./" and every legitimate entry was refused as a traversal.
	projectDir, err = filepath.Abs(projectDir)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve project dir: %w", err)
	}
	zr, err := zip.OpenReader(mpkPath)
	if err != nil {
		return nil, nil, fmt.Errorf("open package %s: %w", filepath.Base(mpkPath), err)
	}
	defer zr.Close()

	declared, listed := declaredProjectFiles(zr.File)
	// The module this package installs, and the version of each styling
	// module the project has, read once and only when needed (#2537).
	installing, _ := ModuleNameInPackage(mpkPath)
	stylingVersions := map[string]string{}

	// Which unpacked trees duplicate a .mpk in this same package.
	twins := map[string]string{}
	for _, f := range zr.File {
		if prefix := unpackedTwinOf(f.Name); prefix != "" {
			twins[prefix] = f.Name
		}
	}

	// Every entry is read and decided on before the first byte is written, so
	// a refused or unreadable entry stops the install with the project as it
	// was (#641).
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		switch f.Name {
		case packageProjectEntry, "package.xml":
			continue // the model and its manifest, handled by the transplant
		}
		if twin, dup := duplicateOfPackagedWidget(f.Name, twins); dup {
			skipped = append(skipped, SkippedFile{
				Path:   f.Name,
				Reason: "unpacked copy of " + twin + ", which this package also ships",
			})
			continue
		}
		// Refuse a path that escapes the project. Nothing in a Mendix package
		// should contain "..", and honouring one would let a package write
		// anywhere on disk.
		//
		// The check is on the JOINED path, not on the entry name: an entry-name
		// test is equally sound but is not the shape CodeQL's go/zipslip query
		// recognises as a sanitizer, so it reported this line while the four
		// other archive extractors in this repo — which already check the joined
		// path — went unflagged. Same guard, one shape, no standing alert.
		clean := filepath.Clean(f.Name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			return nil, skipped, fmt.Errorf("package entry %q would write outside the project", f.Name)
		}

		dst := filepath.Join(projectDir, clean)
		if !strings.HasPrefix(filepath.Clean(dst), filepath.Clean(projectDir)+string(os.PathSeparator)) {
			return nil, skipped, fmt.Errorf("package entry %q would write outside the project", f.Name)
		}
		if !isProjectFile(f.Name, declared, listed) {
			skipped = append(skipped, SkippedFile{Path: f.Name, Reason: ReasonNotAProjectFile})
			continue
		}
		rc, oerr := zipentry.Open(f)
		if oerr != nil {
			return nil, skipped, fmt.Errorf("read %s from the package: %w", f.Name, oerr)
		}
		body, rerr := io.ReadAll(rc)
		_ = rc.Close()
		if rerr != nil {
			return nil, skipped, fmt.Errorf("read %s: %w", f.Name, rerr)
		}
		// A bundled widget never rolls back a newer copy already in the project.
		if isWidgetPackage(f.Name) {
			have, want := widgetVersionOnDisk(dst), widgetVersionInMpk(body)
			if have != "" && want != "" && versionLess(want, have) {
				skipped = append(skipped, SkippedFile{
					Path:    clean,
					Reason:  fmt.Sprintf("package ships %s, project already has %s", want, have),
					Kept:    have,
					Offered: want,
				})
				continue
			}
			// Nor moves a widget past the module that styles it (#2537).
			if module := stylingModuleFor(f.Name); module != "" && have != "" && want != "" &&
				!strings.EqualFold(module, installing) {
				v, read := stylingVersions[module]
				if !read {
					v = stylingModuleVersion(projectDir, module)
					stylingVersions[module] = v
				}
				if v != "" && versionLess(v, want) && versionLess(have, want) {
					skipped = append(skipped, SkippedFile{
						Path: clean,
						Reason: fmt.Sprintf("package ships %s, but its styling comes from the %s module, which is %s here; "+
							"kept %s — update %s to move both (`mxcli marketplace update <id> --to %s`)",
							want, module, v, have, module, want),
						Kept:     have,
						Offered:  want,
						StyledBy: module + " " + v,
					})
					continue
				}
			}
		}
		pending = append(pending, pendingFile{dst: dst, rel: clean, body: body})
	}
	sort.Slice(skipped, func(i, j int) bool { return skipped[i].Path < skipped[j].Path })
	return pending, skipped, nil
}

// writePackageFile writes one bundled file. A variable so a test can make a
// write fail partway, as a full disk or a permission error does (#641).
var writePackageFile = os.WriteFile

// pendingFile is one bundled file InstallPackageFiles has decided to write.
type pendingFile struct {
	dst, rel string
	body     []byte
}

// writePendingFiles writes every file or none of them. A write that fails
// partway (a full disk, a read-only folder) puts back each file it replaced,
// removes each file it created and the directories it had to make, and returns
// the failure: install and update extract before they touch the model, so an
// all-or-nothing extraction is what keeps a failed run from leaving a module
// in the model with none of its Java or theme files on disk (#641).
func writePendingFiles(pending []pendingFile) (err error) {
	type previous struct {
		path   string
		body   []byte
		mode   os.FileMode
		exists bool
	}
	var done []previous
	var madeDirs []string
	defer func() {
		if err == nil {
			return
		}
		for i := len(done) - 1; i >= 0; i-- {
			p := done[i]
			if p.exists {
				_ = os.WriteFile(p.path, p.body, p.mode)
			} else {
				_ = os.Remove(p.path)
			}
		}
		// Deepest first; os.Remove leaves a directory something else filled.
		for i := len(madeDirs) - 1; i >= 0; i-- {
			_ = os.Remove(madeDirs[i])
		}
	}()

	for _, f := range pending {
		dir := filepath.Dir(f.dst)
		made, err := mkdirAllRecording(dir)
		madeDirs = append(madeDirs, made...)
		if err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
		prev := previous{path: f.dst}
		if info, statErr := os.Stat(f.dst); statErr == nil {
			body, rerr := os.ReadFile(f.dst)
			if rerr != nil {
				return fmt.Errorf("read %s before replacing it: %w", f.dst, rerr)
			}
			prev.body, prev.mode, prev.exists = body, info.Mode().Perm(), true
		}
		if werr := writePackageFile(f.dst, f.body, 0o644); werr != nil {
			// A failed write may still have created or truncated the file.
			done = append(done, prev)
			return fmt.Errorf("write %s: %w", f.dst, werr)
		}
		done = append(done, prev)
	}
	return nil
}

// mkdirAllRecording is os.MkdirAll that returns the directories it created,
// outermost first, so a rollback can remove exactly those.
func mkdirAllRecording(dir string) ([]string, error) {
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			break
		}
		missing = append(missing, d)
		if parent := filepath.Dir(d); parent == d {
			break
		}
	}
	made := make([]string, 0, len(missing))
	for i := len(missing) - 1; i >= 0; i-- {
		made = append(made, missing[i])
	}
	// On a partial failure the caller still removes what was made; removing
	// one that was not is harmless.
	return made, os.MkdirAll(dir, 0o755)
}

// duplicateOfPackagedWidget reports whether an entry sits inside an unpacked
// widget tree that the same package also ships as a .mpk.
func duplicateOfPackagedWidget(name string, twins map[string]string) (string, bool) {
	for prefix, mpk := range twins {
		if strings.HasPrefix(name, prefix) {
			return mpk, true
		}
	}
	return "", false
}

// ReasonNotAProjectFile is the SkippedFile reason for an entry package.xml does
// not list: the package's own metadata (License.txt, manifest.json, ...), which
// Studio Pro does not install either.
const ReasonNotAProjectFile = "package metadata: package.xml does not list it as a project file"

// declaredProjectFiles reads the project files a module package's package.xml
// lists under <files>. listed is false when there is no such list at all — no
// package.xml, or one without <files> — which is not the same as an empty list.
func declaredProjectFiles(entries []*zip.File) (declared map[string]bool, listed bool) {
	for _, f := range entries {
		if f.Name != "package.xml" {
			continue
		}
		rc, err := zipentry.Open(f)
		if err != nil {
			return nil, false
		}
		defer rc.Close()
		var manifest struct {
			Files *struct {
				File []struct {
					Path string `xml:"path,attr"`
				} `xml:"file"`
			} `xml:"modelerProject>files"`
		}
		if xml.NewDecoder(rc).Decode(&manifest) != nil || manifest.Files == nil {
			return nil, false
		}
		declared = make(map[string]bool, len(manifest.Files.File))
		for _, d := range manifest.Files.File {
			declared[packagePath(d.Path)] = true
		}
		return declared, true
	}
	return nil, false
}

// isProjectFile reports whether a package entry belongs in the project. With a
// <files> list that list decides. Without one, only an entry at the package
// root is left out: every root entry in the packages measured was metadata, and
// every project file sits under a folder (javasource/, themesource/, widgets/).
//
// An add-on module package (modules/<Name>.mxmodule) is a project file whatever
// the list says: Studio Pro installs it, and without it the add-on's extension
// and document types are missing from the app (ako/mxcli#2205).
func isProjectFile(name string, declared map[string]bool, listed bool) bool {
	if isAddOnModulePackage(name) {
		return true
	}
	name = packagePath(name)
	if listed {
		return declared[name]
	}
	return strings.Contains(name, "/")
}

// packagePath puts a package path in one spelling, so a package.xml entry
// written with Windows separators still matches the archive's.
func packagePath(p string) string {
	return strings.TrimPrefix(strings.ReplaceAll(p, `\`, "/"), "./")
}

// PerformInstall adds a module that is not yet in the project, copying it from
// referenceMpr and installing everything the package ships.
//
// It is PerformUpdate without the parts that only make sense for a replace:
// nothing to capture, nothing to drop. The reason it exists separately from
// `mx module-import` is what makes it worth having — it preserves the project's
// storage format, where module-import rewrites MPR v2 as v1, and it works for
// theme modules, which module-import refuses outright.
func PerformInstall(mprPath, referenceMpr, packageMpk, moduleName, version, versionID string,
	newBackend func() backend.FullBackend) (*UpdateResult, error) {

	// Files first, model second, as in PerformUpdate: a failed extraction
	// leaves no module in the model and no file changed, so the retry is a
	// plain re-run instead of "already installed" (ako/mxcli#641).
	files, skippedFiles, err := InstallPackageFiles(packageMpk, filepath.Dir(mprPath))
	if err != nil {
		return nil, fmt.Errorf("install the package's bundled files (the model was not changed): %w", err)
	}
	copied, err := TransplantModule(referenceMpr, mprPath, moduleName)
	if err != nil {
		return nil, fmt.Errorf("copy the module in: %w", err)
	}
	// A package installed from disk (marketplace install --file) has no
	// marketplace identity. Stamping it FromAppStore with an empty GUID would
	// tell `update` and `diff` that some release is installed while naming
	// none; leaving the module unstamped is the truthful record, and both then
	// report — correctly — that no marketplace content is installed under it.
	if versionID != "" {
		if err := StampMarketplaceVersion(mprPath, moduleName, version, versionID); err != nil {
			return nil, fmt.Errorf("record the installed version: %w", err)
		}
	}
	// Same transplant, same gap: the package's access rules arrive verbatim and
	// nothing has checked them against the entities they govern.
	reconciled, secErr := ReconcileModuleSecurity(mprPath, moduleName, newBackend)
	return &UpdateResult{
		Module:          moduleName,
		ToVersion:       version,
		UnitsCopied:     copied,
		RulesReconciled: reconciled,
		SecurityErr:     secErr,
		FilesInstalled:  files,
		FilesSkipped:    skippedFiles,
	}, nil
}
