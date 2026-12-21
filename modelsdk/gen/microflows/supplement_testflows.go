// SPDX-License-Identifier: Apache-2.0

// Supplement for the two types Mendix 11.18 added for integrated testing:
// the Microflows$Testflow document and the Microflows$AssertAction activity.
//
// Neither is in the reflection data the generator reads (mendixmodelsdk
// 4.117.0 predates 11.18), so they are written here by hand in the generated
// types' shape. Every key is measured from two Studio Pro 11.18.0 testflows
// (ako/TestApp, TestExample module) — see PROPOSAL_native_testflows.md. Do not
// add a property that was not observed: a Testflow is a microflow MINUS nine
// keys (no AllowedModuleRoles, concurrency settings, Url, StableId or action
// infos), and inventing one would make the document Studio Pro does not write.

package microflows

import (
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/modelsdk/element"
	"github.com/mendixlabs/mxcli/modelsdk/property"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func init() {
	codec.DefaultRegistry.Register("Microflows$Testflow", func() element.Element {
		return initTestflow()
	})
	codec.DefaultRegistry.Register("Microflows$AssertAction", func() element.Element {
		return initAssertAction()
	})
}

// ────────────────────────────────────────────────────────
// Testflow
// ────────────────────────────────────────────────────────

// Testflow is a Mendix 11.18 test document: a void microflow body whose
// AssertActions report pass/fail to the runtime's test runner.
type Testflow struct {
	element.Base
	name                *property.Primitive[string]
	documentation       *property.Primitive[string]
	excluded            *property.Primitive[bool]
	exportLevel         *property.Enum[string]
	objectCollection    *property.Part[element.Element]
	flows               *property.PartList[element.Element]
	microflowReturnType *property.Part[element.Element]
	markAsUsed          *property.Primitive[bool]
	returnVariableName  *property.Primitive[string]
	applyEntityAccess   *property.Primitive[bool]
}

func (o *Testflow) Name() string                      { return o.name.Get() }
func (o *Testflow) SetName(v string)                  { o.name.Set(v) }
func (o *Testflow) Documentation() string             { return o.documentation.Get() }
func (o *Testflow) SetDocumentation(v string)         { o.documentation.Set(v) }
func (o *Testflow) Excluded() bool                    { return o.excluded.Get() }
func (o *Testflow) SetExcluded(v bool)                { o.excluded.Set(v) }
func (o *Testflow) ExportLevel() string               { return o.exportLevel.Get() }
func (o *Testflow) SetExportLevel(v string)           { o.exportLevel.Set(v) }
func (o *Testflow) ObjectCollection() element.Element { return o.objectCollection.Get() }
func (o *Testflow) SetObjectCollection(v element.Element) {
	o.objectCollection.Set(v)
}
func (o *Testflow) FlowsItems() []element.Element        { return o.flows.Items() }
func (o *Testflow) AddFlows(v element.Element)           { o.flows.Append(v) }
func (o *Testflow) MicroflowReturnType() element.Element { return o.microflowReturnType.Get() }
func (o *Testflow) SetMicroflowReturnType(v element.Element) {
	o.microflowReturnType.Set(v)
}
func (o *Testflow) MarkAsUsed() bool               { return o.markAsUsed.Get() }
func (o *Testflow) SetMarkAsUsed(v bool)           { o.markAsUsed.Set(v) }
func (o *Testflow) ReturnVariableName() string     { return o.returnVariableName.Get() }
func (o *Testflow) SetReturnVariableName(v string) { o.returnVariableName.Set(v) }
func (o *Testflow) ApplyEntityAccess() bool        { return o.applyEntityAccess.Get() }
func (o *Testflow) SetApplyEntityAccess(v bool)    { o.applyEntityAccess.Set(v) }

// InitFromRaw populates the properties from stored BSON.
func (o *Testflow) InitFromRaw(raw bson.Raw) {
	o.name.Init(raw)
	o.documentation.Init(raw)
	o.excluded.Init(raw)
	if val, err := raw.LookupErr("ExportLevel"); err == nil {
		if s, ok := val.StringValueOK(); ok {
			o.exportLevel.SetFromDecode(s)
		}
	}
	if child, err := codec.DecodeChild(raw, "ObjectCollection"); err == nil {
		o.objectCollection.SetFromDecode(child)
	}
	if children, err := codec.DecodeChildren(raw, "Flows"); err == nil {
		for _, child := range children {
			o.flows.AppendFromDecode(child)
		}
	}
	if child, err := codec.DecodeChild(raw, "MicroflowReturnType"); err == nil {
		o.microflowReturnType.SetFromDecode(child)
	}
	o.markAsUsed.Init(raw)
	o.returnVariableName.Init(raw)
	o.applyEntityAccess.Init(raw)
}

func initTestflow() *Testflow {
	o := &Testflow{}
	o.SetTypeName("Microflows$Testflow")
	o.name = property.NewPrimitive[string]("Name", property.DecodeString)
	o.name.Bind(&o.Base, 0)
	o.documentation = property.NewPrimitive[string]("Documentation", property.DecodeString)
	o.documentation.Bind(&o.Base, 1)
	o.excluded = property.NewPrimitive[bool]("Excluded", property.DecodeBool)
	o.excluded.Bind(&o.Base, 2)
	o.exportLevel = property.NewEnum[string]("ExportLevel")
	o.exportLevel.Bind(&o.Base, 3)
	o.objectCollection = property.NewPart[element.Element]("ObjectCollection")
	o.objectCollection.Bind(&o.Base, 4)
	o.flows = property.NewPartList[element.Element]("Flows")
	o.flows.Bind(&o.Base, 5)
	o.microflowReturnType = property.NewPart[element.Element]("MicroflowReturnType")
	o.microflowReturnType.Bind(&o.Base, 6)
	o.markAsUsed = property.NewPrimitive[bool]("MarkAsUsed", property.DecodeBool)
	o.markAsUsed.Bind(&o.Base, 7)
	o.returnVariableName = property.NewPrimitive[string]("ReturnVariableName", property.DecodeString)
	o.returnVariableName.Bind(&o.Base, 8)
	o.applyEntityAccess = property.NewPrimitive[bool]("ApplyEntityAccess", property.DecodeBool)
	o.applyEntityAccess.Bind(&o.Base, 9)
	o.SetProperties([]element.Property{o.name, o.documentation, o.excluded, o.exportLevel,
		o.objectCollection, o.flows, o.microflowReturnType, o.markAsUsed, o.returnVariableName,
		o.applyEntityAccess})
	return o
}

// NewTestflow creates a new Testflow for user code. Marked dirty (bit 63 = new element).
func NewTestflow() *Testflow {
	o := initTestflow()
	o.MarkDirty(63)
	return o
}

// ────────────────────────────────────────────────────────
// AssertAction
// ────────────────────────────────────────────────────────

// AssertAction is the 11.18 assert activity: a boolean ActualExpression and a
// FailureMessageTemplate (a Microflows$StringTemplate, the same part a log
// message action stores) reported when the expression is false.
type AssertAction struct {
	element.Base
	errorHandlingType      *property.Enum[string]
	actualExpression       *property.Primitive[string]
	failureMessageTemplate *property.Part[element.Element]
}

func (o *AssertAction) ErrorHandlingType() string     { return o.errorHandlingType.Get() }
func (o *AssertAction) SetErrorHandlingType(v string) { o.errorHandlingType.Set(v) }
func (o *AssertAction) ActualExpression() string      { return o.actualExpression.Get() }
func (o *AssertAction) SetActualExpression(v string)  { o.actualExpression.Set(v) }
func (o *AssertAction) FailureMessageTemplate() element.Element {
	return o.failureMessageTemplate.Get()
}
func (o *AssertAction) SetFailureMessageTemplate(v element.Element) {
	o.failureMessageTemplate.Set(v)
}

// InitFromRaw populates the properties from stored BSON.
func (o *AssertAction) InitFromRaw(raw bson.Raw) {
	if val, err := raw.LookupErr("ErrorHandlingType"); err == nil {
		if s, ok := val.StringValueOK(); ok {
			o.errorHandlingType.SetFromDecode(s)
		}
	}
	o.actualExpression.Init(raw)
	if child, err := codec.DecodeChild(raw, "FailureMessageTemplate"); err == nil {
		o.failureMessageTemplate.SetFromDecode(child)
	}
}

func initAssertAction() *AssertAction {
	o := &AssertAction{}
	o.SetTypeName("Microflows$AssertAction")
	o.errorHandlingType = property.NewEnum[string]("ErrorHandlingType")
	o.errorHandlingType.Bind(&o.Base, 0)
	o.actualExpression = property.NewPrimitive[string]("ActualExpression", property.DecodeString)
	o.actualExpression.Bind(&o.Base, 1)
	o.failureMessageTemplate = property.NewPart[element.Element]("FailureMessageTemplate")
	o.failureMessageTemplate.Bind(&o.Base, 2)
	o.SetProperties([]element.Property{o.errorHandlingType, o.actualExpression, o.failureMessageTemplate})
	return o
}

// NewAssertAction creates a new AssertAction for user code. Marked dirty (bit 63 = new element).
func NewAssertAction() *AssertAction {
	o := initAssertAction()
	o.MarkDirty(63)
	return o
}
