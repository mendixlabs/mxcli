// SPDX-License-Identifier: Apache-2.0

package catalog

import (
	"strconv"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/bsoncompat"
)

// Published SOAP web services (ako/mxcli#1295).
//
// A published web service unit holds one or more VersionedService
// parts, each with its own operations. An operation names, by qualified name,
// the microflow it runs; a version may name a header microflow (custom header
// authentication) and the import mapping that reads the header. Like a
// published REST operation, each is an entry point: nothing in the model calls
// the microflow, so without an edge from the operation the microflow read as
// dead to every reachability question.
//
// There is no typed lister for these documents, so the pass reads the raw unit
// and walks the parts by their storage keys — which are not all the
// metamodel's: Studio Pro stores the versions under VersionedWebServices (the
// metamodel says VersionedServices) and a version's header import mapping
// under ImportMapping (HeaderImportMapping), measured on the Studio
// Pro-authored service in ako/TestApp. Reading the metamodel's key gives a
// service with no operations, and the generated types decode it that way too. Only the handful of values the
// tables carry are read; the rest of the document is never decoded into types.

// publishedWebServiceType is the unit's storage $Type. The metamodel calls the
// document WebServices$PublishedWebService, but that is not what is stored:
// Mendix 11.12's mx rejects a unit of that $Type with
// TypeCacheUnknownTypeException and loads WebServices$PublishedService as a
// PublishedWebService (measured with `mx check` and `mx dump-mpr`). The parts
// are read by key, so their storage names (VersionedServiceImpl,
// PublishedOperationImpl in the generated registry) are not matched.
const publishedWebServiceType = "WebServices$PublishedService"

// publishedWebService is the part of a published web service document the
// catalog records.
type publishedWebService struct {
	Name, Documentation string
	Excluded            bool
	Versions            []publishedWebServiceVersion
}

type publishedWebServiceVersion struct {
	VersionNumber        int64
	Caption              string
	TargetNamespace      string
	HeaderAuthentication string
	HeaderMicroflow      string
	HeaderImportMapping  string
	Operations           []publishedWebServiceOperation
}

type publishedWebServiceOperation struct {
	ID, Name, Microflow, Description, Documentation string
	ParameterCount                                  int
}

// parsePublishedWebService reads a published web service document.
func parsePublishedWebService(doc bson.M) publishedWebService {
	svc := publishedWebService{
		Name:          extractString(doc["Name"]),
		Documentation: extractString(doc["Documentation"]),
		Excluded:      doc["Excluded"] == true,
	}
	for _, v := range getBsonArrayElements(firstPresent(doc, "VersionedWebServices", "VersionedServices")) {
		vd, ok := asBsonM(v)
		if !ok {
			continue
		}
		ver := publishedWebServiceVersion{
			VersionNumber:        anyInt64(vd["VersionNumber"]),
			Caption:              extractString(vd["Caption"]),
			TargetNamespace:      extractString(vd["TargetNamespace"]),
			HeaderAuthentication: extractString(vd["HeaderAuthentication"]),
			HeaderMicroflow:      extractString(vd["HeaderMicroflow"]),
			HeaderImportMapping:  extractString(firstPresent(vd, "ImportMapping", "HeaderImportMapping")),
		}
		for _, o := range getBsonArrayElements(vd["Operations"]) {
			od, ok := asBsonM(o)
			if !ok {
				continue
			}
			ver.Operations = append(ver.Operations, publishedWebServiceOperation{
				ID:             extractBsonID(od["$ID"]),
				Name:           extractString(od["Name"]),
				Microflow:      extractString(od["Microflow"]),
				Description:    extractString(od["Description"]),
				Documentation:  extractString(od["Documentation"]),
				ParameterCount: len(getBsonArrayElements(od["Parameters"])),
			})
		}
		svc.Versions = append(svc.Versions, ver)
	}
	return svc
}

// firstPresent returns the value of the first of keys the document has. The
// stored key comes first; the metamodel's name is the fallback.
func firstPresent(doc bson.M, keys ...string) any {
	for _, k := range keys {
		if v, ok := doc[k]; ok {
			return v
		}
	}
	return nil
}

// asBsonM accepts a part as the decoder hands it over.
func asBsonM(v any) (bson.M, bool) {
	switch d := v.(type) {
	case bson.M:
		return d, true
	case map[string]any:
		return bson.M(d), true
	case bson.D:
		m := bson.M{}
		for _, e := range d {
			m[e.Key] = e.Value
		}
		return m, true
	}
	return nil, false
}

func anyInt64(v any) int64 {
	switch n := v.(type) {
	case int32:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}

// publishedWebServiceOpName is the name an operation is known by in the
// reference graph: the service's qualified name and the operation, with the
// version when the service publishes more than one.
func publishedWebServiceOpName(serviceQN string, version int64, versions int, op string) string {
	if versions > 1 {
		return serviceQN + " v" + strconv.FormatInt(version, 10) + " " + op
	}
	return serviceQN + " " + op
}

// buildPublishedWebServices catalogs published SOAP web services, one row per
// service and one per operation of each of its versions, and collects the
// edges from each operation to the microflow it runs and from the service to
// a version's header microflow.
func (b *Builder) buildPublishedWebServices() error {
	units, err := b.lister().ListRawUnitsByType(publishedWebServiceType)
	if err != nil {
		return err
	}

	svcStmt, err := b.tx.Prepare(`
		INSERT INTO published_web_services_data
		(Id, Name, QualifiedName, ModuleName, Folder, Documentation, Excluded,
		 VersionCount, OperationCount, LatestVersion, TargetNamespace,
		 HeaderAuthentication, HeaderMicroflow, HeaderImportMapping,
		 ProjectId, SnapshotId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer svcStmt.Close()

	opStmt, err := b.tx.Prepare(`
		INSERT INTO published_web_service_operations_data
		(Id, ServiceId, ServiceQualifiedName, VersionNumber, Name, Microflow,
		 Description, Documentation, ParameterCount, ModuleName,
		 ProjectId, SnapshotId)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer opStmt.Close()

	projectID, snapshotID := b.snapshotMeta()

	count := 0
	for _, u := range units {
		// ListRawUnitsByType matches a prefix: WebServices$PublishedService
		// is not a prefix of another type today, but take this type only.
		if u.Type != "" && u.Type != publishedWebServiceType {
			continue
		}
		if !b.own(string(u.ID)) {
			continue
		}
		var doc bson.M
		if err := bsoncompat.UnmarshalDocM(u.Contents, &doc); err != nil {
			continue
		}
		svc := parsePublishedWebService(doc)
		if svc.Name == "" {
			continue
		}
		moduleID := b.hierarchy.findModuleID(u.ContainerID)
		moduleName := b.hierarchy.getModuleName(moduleID)
		qualifiedName := moduleName + "." + svc.Name

		// The newest version describes the service as it is published now.
		var latest publishedWebServiceVersion
		opCount := 0
		for i, v := range svc.Versions {
			opCount += len(v.Operations)
			if i == 0 || v.VersionNumber >= latest.VersionNumber {
				latest = v
			}
		}

		if _, err := svcStmt.Exec(
			string(u.ID), svc.Name, qualifiedName, moduleName,
			b.hierarchy.buildFolderPath(u.ContainerID), svc.Documentation,
			boolToInt(svc.Excluded), len(svc.Versions), opCount,
			latest.VersionNumber, latest.TargetNamespace,
			latest.HeaderAuthentication, nullIfEmpty(latest.HeaderMicroflow),
			nullIfEmpty(latest.HeaderImportMapping), projectID, snapshotID,
		); err != nil {
			return err
		}

		headerMicroflows := make([]string, 0, len(svc.Versions))
		for _, v := range svc.Versions {
			headerMicroflows = append(headerMicroflows, v.HeaderMicroflow)
			for _, op := range v.Operations {
				if op.ID == "" {
					continue
				}
				if _, err := opStmt.Exec(
					op.ID, string(u.ID), qualifiedName, v.VersionNumber, op.Name,
					nullIfEmpty(op.Microflow), op.Description, op.Documentation,
					op.ParameterCount, moduleName, projectID, snapshotID,
				); err != nil {
					return err
				}
				b.addServiceMicroflowRefs(RefObjectPublishedWebServiceOperation, model.ID(op.ID),
					publishedWebServiceOpName(qualifiedName, v.VersionNumber, len(svc.Versions), op.Name),
					moduleName, RefKindPublish, op.Microflow)
			}
		}
		// A header microflow authenticates every operation of its version;
		// the edge comes from the service, as a published REST service's
		// authentication microflow does.
		b.addServiceMicroflowRefs(RefObjectPublishedWebService, model.ID(u.ID), qualifiedName,
			moduleName, RefKindPublish, headerMicroflows...)
		count++
	}
	b.disown()

	b.report("Published Web Services", count)
	return nil
}
