// SPDX-License-Identifier: Apache-2.0

package canon

import (
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/modelsdk/version"
)

// slashlessPageURLSince is the first version whose page URL does not start
// with a slash. Measured: MxBuild 9.24.46 reports CE0560 "The URL of the page
// must start with a slash." for `tasks` and checks `/tasks` clean; 10.24 and
// 11.x report CE0899 "The URL not must start with a slash." for `/tasks`
// (ako/mxcli#2932, #1163). 10.0 reworked page URLs and is taken as the
// cutoff; 10.0–10.23 is not measured.
var slashlessPageURLSince = version.Version{Major: 10}

// slashPageURL gives a page's URL the leading slash a version before
// slashlessPageURLSince requires. The writers build the 10+ form, so a script's
// `url: 'tasks'` builds on every version; a URL already slashed is kept.
func (l *shapeLowering) slashPageURL(d bson.D) {
	i := shapeIndex(d, "Url")
	if i < 0 {
		return
	}
	url, _ := d[i].Value.(string)
	if url == "" || strings.HasPrefix(url, "/") {
		return
	}
	d[i].Value = "/" + url
	l.changed = true
}
