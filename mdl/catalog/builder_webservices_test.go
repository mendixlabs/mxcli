// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/types"
	"github.com/mendixlabs/mxcli/model"
)

// A published SOAP operation is an entry point of the same shape as a published
// REST operation: the document names a microflow by qualified name and runs it,
// and nothing in the model calls that microflow. The catalog had no table for
// published web services at all, so a microflow behind a SOAP operation had no
// inbound reference — listed by GRAPH_DEAD_ASSETS and reported by QUAL004 as
// "not called from anywhere" — and a Starlark rule could not see the service
// (ako/mxcli#1295).

const wsModuleID = model.ID("mod-ws")

// wsPart builds a Mendix part: $ID and $Type, then the given keys.
func wsPart(id, typ string, kv ...any) bson.D {
	d := bson.D{{Key: "$ID", Value: id}, {Key: "$Type", Value: typ}}
	for i := 0; i+1 < len(kv); i += 2 {
		d = append(d, bson.E{Key: kv[i].(string), Value: kv[i+1]})
	}
	return d
}

// wsList is a part list as Mendix stores it: the list marker, then the parts.
func wsList(parts ...bson.D) bson.A {
	a := bson.A{int32(2)}
	for _, p := range parts {
		a = append(a, p)
	}
	return a
}

// soapServiceUnit is one published web service, as Studio Pro stores it, with
// a single version holding the given operations.
func soapServiceUnit(t *testing.T, headerMicroflow string, ops ...bson.D) *types.RawUnit {
	t.Helper()
	doc := wsPart("svc-1", "WebServices$PublishedService",
		"Name", "OrderService",
		"Documentation", "Orders over SOAP",
		"Excluded", false,
		"ExportLevel", "Hidden",
		"VersionedWebServices", wsList(wsPart("ver-1", "WebServices$VersionedServiceImpl",
			"Caption", "Order service",
			"Description", "",
			"Documentation", "",
			"HeaderAuthentication", "UsernamePassword",
			"ImportMapping", "",
			"HeaderMicroflow", headerMicroflow,
			"TargetNamespace", "http://www.example.com/",
			"VersionNumber", int64(1),
			"Operations", wsList(ops...),
		)),
	)
	raw, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return &types.RawUnit{ID: "svc-1", ContainerID: wsModuleID, Type: "WebServices$PublishedService", Contents: raw}
}

func soapOperation(id, name, microflow string, params int) bson.D {
	var ps []bson.D
	for i := 0; i < params; i++ {
		ps = append(ps, wsPart(id+"-p", "WebServices$PublishedParameter", "IsOptional", false))
	}
	return wsPart(id, "WebServices$PublishedOperationImpl",
		"Name", name,
		"Microflow", microflow,
		"Description", "",
		"Documentation", "",
		"Parameters", wsList(ps...),
	)
}

// soapFixture runs buildPublishedWebServices and the refs pass over units.
func soapFixture(t *testing.T, units ...*types.RawUnit) *Catalog {
	t.Helper()
	cat, err := New()
	if err != nil {
		t.Fatalf("new catalog: %v", err)
	}
	t.Cleanup(func() { cat.Close() })

	tx, err := cat.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	b := &Builder{
		catalog: cat,
		reader: &mock.MockBackend{
			ListRawUnitsByTypeFunc: func(prefix string) ([]*types.RawUnit, error) {
				var out []*types.RawUnit
				for _, u := range units {
					if strings.HasPrefix(u.Type, prefix) {
						out = append(out, u)
					}
				}
				return out, nil
			},
		},
		snapshot: &Snapshot{ID: "snap-1"},
		hierarchy: &hierarchy{
			moduleIDs:       map[model.ID]bool{wsModuleID: true},
			moduleNames:     map[model.ID]string{wsModuleID: "Orders"},
			containerParent: map[model.ID]model.ID{},
			folderNames:     map[model.ID]string{},
		},
		tx:       wrapTx(tx),
		fullMode: true,
	}
	if err := b.buildPublishedWebServices(); err != nil {
		t.Fatalf("buildPublishedWebServices: %v", err)
	}
	stmt, err := b.tx.Prepare(`
		INSERT INTO refs (SourceType, SourceId, SourceName, TargetType, TargetId, TargetName, RefKind, ModuleName, ProjectId, SnapshotId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	projectID, snapshotID := b.snapshotMeta()
	b.extractServiceMicroflowRefs(stmt, projectID, snapshotID)
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return cat
}

func TestPublishedWebServiceRows(t *testing.T) {
	cat := soapFixture(t, soapServiceUnit(t, "Orders.ValidateHeader",
		soapOperation("op-1", "GetOrder", "Orders.GetOrder", 2),
		soapOperation("op-2", "Draft", "", 0),
	))

	got := agentQueryRows(t, cat, `
		SELECT Name, QualifiedName, ModuleName, Documentation, Excluded, VersionCount,
		       OperationCount, LatestVersion, TargetNamespace, HeaderAuthentication,
		       HeaderMicroflow, HeaderImportMapping
		FROM published_web_services`)
	want := []string{"OrderService|Orders.OrderService|Orders|Orders over SOAP|0|1|2|1|http://www.example.com/|UsernamePassword|Orders.ValidateHeader|∅"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("published_web_services:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `
		SELECT Id, ServiceId, ServiceQualifiedName, VersionNumber, Name, Microflow, ParameterCount, ModuleName
		FROM published_web_service_operations ORDER BY Name`)
	want = []string{
		"op-2|svc-1|Orders.OrderService|1|Draft|∅|0|Orders",
		"op-1|svc-1|Orders.OrderService|1|GetOrder|Orders.GetOrder|2|Orders",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("published_web_service_operations:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `SELECT Id, ObjectType, QualifiedName FROM objects WHERE ObjectType = 'PUBLISHED_WEB_SERVICE'`)
	if len(got) != 1 || got[0] != "svc-1|PUBLISHED_WEB_SERVICE|Orders.OrderService" {
		t.Errorf("objects: got %q", got)
	}
}

// TestPublishedWebServiceEmitsPublishEdges pins the edges: one from each
// operation that names a microflow, joinable back to its operation row, and one
// from the service to its header microflow. An operation naming no microflow
// gets none — an edge to "" would collide with every other unnamed target.
func TestPublishedWebServiceEmitsPublishEdges(t *testing.T) {
	cat := soapFixture(t, soapServiceUnit(t, "Orders.ValidateHeader",
		soapOperation("op-1", "GetOrder", "Orders.GetOrder", 1),
		soapOperation("op-2", "Draft", "", 0),
	))

	got := agentQueryRows(t, cat, `
		SELECT SourceType, SourceId, SourceName, TargetType, TargetName, RefKind, ModuleName
		FROM refs ORDER BY SourceType`)
	want := []string{
		"PUBLISHED_WEB_SERVICE|svc-1|Orders.OrderService|MICROFLOW|Orders.ValidateHeader|publish|Orders",
		"PUBLISHED_WEB_SERVICE_OPERATION|op-1|Orders.OrderService GetOrder|MICROFLOW|Orders.GetOrder|publish|Orders",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("refs:\n got %q\nwant %q", got, want)
	}

	joined := agentQueryRows(t, cat, `
		SELECT o.Name FROM refs r
		JOIN published_web_service_operations_data o ON o.Id = r.SourceId
		WHERE r.SourceType = 'PUBLISHED_WEB_SERVICE_OPERATION'`)
	if len(joined) != 1 || joined[0] != "GetOrder" {
		t.Errorf("the operation edge does not join to its operation row: %q", joined)
	}
}

// Two versions of one service publish the same operation name twice; the edge
// names carry the version so the two are told apart.
func TestPublishedWebServiceVersionsAreNamedApart(t *testing.T) {
	if got := publishedWebServiceOpName("M.S", 2, 2, "Op"); got != "M.S v2 Op" {
		t.Errorf("two versions: %q", got)
	}
	if got := publishedWebServiceOpName("M.S", 1, 1, "Op"); got != "M.S Op" {
		t.Errorf("one version: %q", got)
	}
}

// TestTestAppPublishedWebService reads the Studio Pro-authored published web
// service in ako/TestApp (Services.OrdersWS, three operations). Its versions
// are stored under VersionedWebServices — not the metamodel's
// VersionedServices, which reads as a service with no operations — and the
// header import mapping under ImportMapping.
func TestTestAppPublishedWebService(t *testing.T) {
	cat := testAppActivities(t)

	got := agentQueryRows(t, cat, `
		SELECT QualifiedName, VersionCount, OperationCount, LatestVersion, TargetNamespace,
		       HeaderAuthentication, HeaderMicroflow, HeaderImportMapping
		FROM published_web_services`)
	want := []string{"Services.OrdersWS|1|3|0|http://www.example.com/|None|∅|∅"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("published_web_services:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `
		SELECT Name, Microflow, ParameterCount, Documentation
		FROM published_web_service_operations ORDER BY Name`)
	want = []string{
		"GetCustomerOrders|Services.GetCustomerOrders|1|Get all orders of specified customer",
		"GetOrder|Services.GetOrder|1|",
		"SaveOrder|Services.SaveOrder|1|Save an order",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("published_web_service_operations:\n got %q\nwant %q", got, want)
	}

	got = agentQueryRows(t, cat, `
		SELECT SourceName, TargetName FROM refs
		WHERE SourceType = 'PUBLISHED_WEB_SERVICE_OPERATION' AND RefKind = 'publish'
		ORDER BY TargetName`)
	want = []string{
		"Services.OrdersWS GetCustomerOrders|Services.GetCustomerOrders",
		"Services.OrdersWS GetOrder|Services.GetOrder",
		"Services.OrdersWS SaveOrder|Services.SaveOrder",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("refs:\n got %q\nwant %q", got, want)
	}
}
