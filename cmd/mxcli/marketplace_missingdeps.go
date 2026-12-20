// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	mpinstall "github.com/mendixlabs/mxcli/cmd/mxcli/marketplace"
	mp "github.com/mendixlabs/mxcli/internal/marketplace"
)

// findMissingDependencies is a seam for tests.
var findMissingDependencies = mpinstall.FindMissingDependencies

// depCatalog returns the marketplace catalog used to turn a missing module or
// widget into an install command. It may return nil (no catalog at hand), in
// which case a search command is printed instead.
type depCatalog func() []mp.Content

// onlineDepCatalog serves the catalog from the cache 'marketplace search'
// keeps, fetching it through the client when the cache is stale. A failure
// only costs the install commands, never the install.
func onlineDepCatalog(ctx context.Context, client *mp.Client, profile string) depCatalog {
	return func() []mp.Content {
		cache := &mp.CatalogCache{Path: marketplaceCachePath(profile)}
		if items, fresh := cache.Load(); fresh {
			return items
		}
		items, err := client.ListAll(ctx)
		if err != nil {
			return nil
		}
		_ = cache.Save(items)
		return items
	}
}

// offlineDepCatalog is the --file variant: no PAT and no network, so only a
// fresh on-disk cache is used.
func offlineDepCatalog(profile string) depCatalog {
	return func() []mp.Content {
		cache := &mp.CatalogCache{Path: marketplaceCachePath(profile)}
		if items, fresh := cache.Load(); fresh {
			return items
		}
		return nil
	}
}

// reportMissingDependencies names the modules and pluggable widgets an
// installed module refers to that the project lacks, each with the command
// that installs it. A marketplace package declares no dependencies — neither
// the API nor package.xml / manifest.json carries any — so this is read from
// the installed model, and the install cannot fetch them itself. Without the
// report the first sign is ~50 CE1613 / CE0462 errors from mxbuild, one build
// cycle per missing layer (ako/mxcli#1409, upstream mendixlabs/mxcli#1527).
func reportMissingDependencies(out io.Writer, mprPath, moduleName string, catalog depCatalog) {
	missing, err := findMissingDependencies(mprPath, moduleName)
	if err != nil {
		fmt.Fprintf(out, "\n  Warning: could not check %q for dependencies the project lacks: %v\n", moduleName, err)
		return
	}
	if missing.Empty() {
		return
	}

	var items []mp.Content
	if catalog != nil {
		items = catalog()
	}

	fmt.Fprintf(out, "\n  Warning: %q refers to %s this project does not have.\n",
		moduleName, dependencyCounts(len(missing.Modules), len(missing.Widgets)))
	fmt.Fprintln(out, "  mxbuild reports these as errors (CE1613, CE0462) until they are installed.")
	fmt.Fprintln(out, "  A marketplace package declares no dependencies, so install cannot add them itself:")
	for _, m := range missing.Modules {
		eg := strings.Join(m.Examples, ", ")
		if m.Count > len(m.Examples) {
			eg += ", ..."
		}
		fmt.Fprintf(out, "    module %s (%d referenced: %s)\n", m.Name, m.Count, eg)
		fmt.Fprintf(out, "        %s\n", dependencyInstallCommand(moduleContent(items, m.Name), m.Name, mprPath))
	}
	for _, id := range missing.Widgets {
		name := id[strings.LastIndexByte(id, '.')+1:]
		fmt.Fprintf(out, "    widget %s\n", id)
		var c *mp.Content
		if items != nil {
			c, _ = widgetContent(items, name)
		}
		fmt.Fprintf(out, "        %s\n", dependencyInstallCommand(c, name, mprPath))
	}
}

func dependencyCounts(modules, widgets int) string {
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	switch {
	case widgets == 0:
		return plural(modules, "module", "modules")
	case modules == 0:
		return plural(widgets, "widget", "widgets")
	}
	return plural(modules, "module", "modules") + " and " + plural(widgets, "widget", "widgets")
}

func dependencyInstallCommand(c *mp.Content, name, mprPath string) string {
	if c != nil {
		return fmt.Sprintf("mxcli marketplace install %d -p %s   # %s", c.ContentID, mprPath, c.LatestVersion.Name)
	}
	return fmt.Sprintf("mxcli marketplace search %q   # then install the right one", name)
}

// moduleContent finds a module's catalog item by its folded name ("Database
// Connector" for DatabaseConnector). Only a unique exact match is used: a
// module name is all there is, and two candidates are not guessed between.
func moduleContent(catalog []mp.Content, moduleName string) *mp.Content {
	var found *mp.Content
	for i, c := range catalog {
		if c.Type != "Module" || c.LatestVersion == nil || foldName(c.LatestVersion.Name) != foldName(moduleName) {
			continue
		}
		if found != nil {
			return nil
		}
		found = &catalog[i]
	}
	return found
}
