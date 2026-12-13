// SPDX-License-Identifier: Apache-2.0

package pagemutator

import (
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/bsonnav"
	"github.com/mendixlabs/mxcli/sdk/pages"
)

// EnclosingContainerVariable reports what a `$container.Attr` binding on a
// widget at anchor stores, when container is a data container whose children
// include anchor (or, with includeAnchor, is anchor itself): the
// Forms$PageVariable it reads through, and the entity the container shows
// (ako/mxcli#3060). CREATE PAGE knows the containers it is inside of as it
// builds; an ALTER builds one widget, so it asks the stored document. Without
// this, `$dvProject.Title` on a text inside a gallery inside dvProject lost
// `$dvProject` and bound Title on the gallery's entity — CE1613.
//
// The variable is the one registerDataViewVariable records on CREATE: the
// widget, plus a data view's page or snippet parameter in its slot.
func (m *Mutator) EnclosingContainerVariable(anchor, container string, includeAnchor bool) (pages.WidgetVariable, string, bool) {
	res := m.widgetFinder(m.rawData, container)
	if res == nil || res.widget == nil {
		return pages.WidgetVariable{}, "", false
	}
	ds := widgetOwnDataSourceDoc(res.widget)
	if ds == nil {
		return pages.WidgetVariable{}, "", false
	}
	if !(includeAnchor && anchor == container) && !holdsWidgetNamed(res.widget, anchor) {
		return pages.WidgetVariable{}, "", false
	}
	entity := resolveSourceScope(m.rawData, ds).Entity
	if entity == "" {
		return pages.WidgetVariable{}, "", false
	}
	wv := pages.WidgetVariable{Widget: container}
	if bsonnav.DGetString(ds, "$Type") == "Forms$DataViewSource" {
		if sv := bsonnav.DGetDoc(ds, "SourceVariable"); sv != nil {
			if p := bsonnav.DGetString(sv, "PageParameter"); p != "" {
				wv.Variable = p
			} else if p := bsonnav.DGetString(sv, "SnippetParameter"); p != "" {
				wv.Variable, wv.Kind = p, "snippet"
			}
		}
	}
	return wv, entity, true
}

// holdsWidgetNamed reports whether any document below w (not w itself) is a
// widget named name.
func holdsWidgetNamed(w bson.D, name string) bool {
	var walk func(v any) bool
	walk = func(v any) bool {
		switch x := v.(type) {
		case bson.D:
			if bsonnav.DGetString(x, "Name") == name && bsonnav.DGetString(x, "$Type") != "" {
				return true
			}
			for _, e := range x {
				if walk(e.Value) {
					return true
				}
			}
		case bson.A:
			for _, e := range x {
				if walk(e) {
					return true
				}
			}
		}
		return false
	}
	for _, e := range w {
		if e.Key == "Name" {
			continue
		}
		if walk(e.Value) {
			return true
		}
	}
	return false
}
