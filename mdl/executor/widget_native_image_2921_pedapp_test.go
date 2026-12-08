// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/modelsdk/widgets/mpk"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#2921 (mendixlabs/mxcli#2062): the native Image widget's
// `imageObject` is an image-typed property, which the generated definition did
// not map. check warned MDL-WIDGET06, exec stored the collection entry's name in
// the value's PrimitiveValue, mx check reported "No image selected." and
// describe printed the value back as if it were set. The web Image takes the
// same reference as `Image:`, so the native one now answers to both.
func TestNativeImageObjectIsStored(t *testing.T) {
	for _, prop := range []string{"imageObject", "Image"} {
		t.Run(prop, func(t *testing.T) {
			exec, out, dir := openPedAppCopy(t)
			writeNativeImagePackage(t, dir)
			exec, out = reconnectPedApp(t, exec, dir)

			src := "mdl 1;\ncreate page MyFirstModule.NativeImageProbe (\n" +
				"  Title: 'Native image probe',\n  Layout: Atlas_Core.NativePhone_Default\n) {\n" +
				"  nativeimage imgProbe (\n    " + prop + ": 'MyFirstModule.Images._2'\n  )\n};"
			if err := agreeExec(t, exec, src); err != nil {
				t.Fatalf("exec: %v\n%s", err, out.String())
			}
			if strings.Contains(out.String(), "MDL-WIDGET06") {
				t.Errorf("imageObject is still reported as not persisted:\n%s", out.String())
			}
			image, primitive := storedNativeImageObject(t, exec)
			if image != "MyFirstModule.Images._2" || primitive != "" {
				t.Fatalf("stored imageObject {Image: %q, PrimitiveValue: %q}, want the entry in Image (mx: \"No image selected.\")",
					image, primitive)
			}

			desc := describeOn(t, exec, out, "MyFirstModule.NativeImageProbe")
			if !strings.Contains(desc, "imageObject: 'MyFirstModule.Images._2'") {
				t.Fatalf("describe does not print the stored image:\n%s", desc)
			}
			out.Reset()
			if err := agreeExec(t, exec, desc); err != nil {
				t.Fatalf("re-exec describe: %v\n%s", err, out.String())
			}
			if !strings.Contains(out.String(), "Unchanged") {
				t.Errorf("re-running describe's text is not Unchanged:\n%s", out.String())
			}
		})
	}
}

// writeNativeImagePackage zips testdata/native-image-3.2.0 into the project's
// widgets folder, as Studio Pro finds a package.
func writeNativeImagePackage(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "widgets"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "widgets", "com.mendix.widget.native.Image.mpk"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, name := range []string{"package.xml", "Image.xml"} {
		body, err := os.ReadFile(filepath.Join("testdata", "native-image-3.2.0", name))
		if err != nil {
			t.Fatal(err)
		}
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	mpk.ClearCache()
	t.Cleanup(mpk.ClearCache)
}

// storedNativeImageObject is the Image and PrimitiveValue of imgProbe's
// stored imageObject value.
func storedNativeImageObject(t *testing.T, exec *Executor) (image, primitive string) {
	t.Helper()
	ctx := exec.newExecContext(context.Background())
	unit, err := ctx.Backend.GetRawUnitByName("page", "MyFirstModule.NativeImageProbe")
	if err != nil || unit == nil {
		t.Fatalf("raw page: %v", err)
	}
	var doc bson.D
	if err := bson.Unmarshal(unit.Contents, &doc); err != nil {
		t.Fatal(err)
	}
	v := widgetProp(t, namedDoc(t, doc, "imgProbe"), "imageObject")
	return bsonString(v, "Image"), bsonString(v, "PrimitiveValue")
}
