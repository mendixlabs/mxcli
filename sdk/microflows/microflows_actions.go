// SPDX-License-Identifier: Apache-2.0

// Package microflows - Action types for microflows
package microflows

import (
	"strings"

	"github.com/mendixlabs/mxcli/model"
)

// MicroflowAction is the base interface for all microflow actions.
type MicroflowAction interface {
	isMicroflowAction()
}

// Object Actions

// CreateObjectAction creates a new object.
type CreateObjectAction struct {
	model.BaseElement
	ErrorHandlingType   ErrorHandlingType `json:"errorHandlingType,omitempty"`
	EntityID            model.ID          `json:"entityId"`
	EntityQualifiedName string            `json:"entityQualifiedName"` // BY_NAME_REFERENCE
	OutputVariable      string            `json:"outputVariable,omitempty"`
	Commit              CommitType        `json:"commit"`
	RefreshInClient     bool              `json:"refreshInClient"`
	InitialMembers      []*MemberChange   `json:"initialMembers,omitempty"`
}

func (CreateObjectAction) isMicroflowAction() {}

// ChangeObjectAction changes an existing object.
type ChangeObjectAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	ChangeVariable    string            `json:"changeVariable"`
	Commit            CommitType        `json:"commit"`
	RefreshInClient   bool              `json:"refreshInClient"`
	Changes           []*MemberChange   `json:"changes,omitempty"`
}

func (ChangeObjectAction) isMicroflowAction() {}

// DeleteObjectAction deletes an object.
type DeleteObjectAction struct {
	model.BaseElement
	// ErrorHandlingType is set only when the author wrote an ON ERROR clause.
	// Studio Pro writes no key at all for a delete, so an empty value keeps the
	// document byte-identical to what it has always been.
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	DeleteVariable    string            `json:"deleteVariable"`
	RefreshInClient   bool              `json:"refreshInClient"`
}

func (DeleteObjectAction) isMicroflowAction() {}

// CommitObjectsAction commits one or more objects.
//
// WithEvents mirrors the stored BSON property, so unlike ast.MfCommitStmt —
// which models the MDL statement, where an absent modifier means the Mendix
// default — its zero value is a real setting and not the default one. Studio Pro
// writes true for a fresh Commit activity (#895), so anything constructing this
// action has to say so; leaving the field out means events OFF.
type CommitObjectsAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	CommitVariable    string            `json:"commitVariable"`
	WithEvents        bool              `json:"withEvents"`
	RefreshInClient   bool              `json:"refreshInClient"`
}

func (CommitObjectsAction) isMicroflowAction() {}

// RollbackObjectAction rolls back an object.
type RollbackObjectAction struct {
	model.BaseElement
	RollbackVariable string `json:"rollbackVariable"`
	RefreshInClient  bool   `json:"refreshInClient"`
	// ErrorHandlingType is empty unless the author wrote an `on error` clause:
	// the writer has never stored one on a rollback (mendixlabs/mxcli#1252).
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (RollbackObjectAction) isMicroflowAction() {}

// SendExternalObjectAction is Studio Pro's "Send external object"
// (Microflows$SendExternalObject): it saves a changed external (OData) object
// through its consumed service, which a plain commit on one cannot do.
type SendExternalObjectAction struct {
	model.BaseElement
	Variable          string            `json:"variable"`
	RefreshInClient   bool              `json:"refreshInClient"`
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (SendExternalObjectAction) isMicroflowAction() {}

// DeleteExternalObjectAction is Studio Pro's "Delete external object"
// (Microflows$DeleteExternalObject).
type DeleteExternalObjectAction struct {
	model.BaseElement
	Variable          string            `json:"variable"`
	RefreshInClient   bool              `json:"refreshInClient"`
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (DeleteExternalObjectAction) isMicroflowAction() {}

// MemberChange represents a change to a member (attribute or association).
type MemberChange struct {
	model.BaseElement
	AttributeID              model.ID         `json:"attributeId,omitempty"`
	AttributeQualifiedName   string           `json:"attributeQualifiedName,omitempty"` // BY_NAME_REFERENCE: Module.Entity.Attribute
	AssociationID            model.ID         `json:"associationId,omitempty"`
	AssociationQualifiedName string           `json:"associationQualifiedName,omitempty"` // BY_NAME_REFERENCE: Module.Association
	Type                     MemberChangeType `json:"type"`
	Value                    string           `json:"value,omitempty"`
}

// MemberChangeType represents how a member is changed.
type MemberChangeType string

const (
	MemberChangeTypeSet    MemberChangeType = "Set"
	MemberChangeTypeAdd    MemberChangeType = "Add"
	MemberChangeTypeRemove MemberChangeType = "Remove"
)

// CommitType represents how objects are committed.
type CommitType string

// Mendix defines exactly three values (Microflows$Commit). "YesWithEvents" and
// "NoEvent" were never among them — they matched nothing in a real project and
// forced mfCommitType to translate CommitTypeNoEvent into "YesWithoutEvents" to
// stay correct. The set below is the canonical one; see
// modelsdk/gen/microflows/enums.go (CommitEnum) and
// docs/05-mdl-specification/10-bson-mapping.md.
const (
	CommitTypeYes              CommitType = "Yes"
	CommitTypeYesWithoutEvents CommitType = "YesWithoutEvents"
	CommitTypeNo               CommitType = "No"
)

// Retrieve Actions

// RetrieveAction retrieves objects from the database.
type RetrieveAction struct {
	model.BaseElement
	// ErrorHandlingType is set only when the author wrote an ON ERROR clause;
	// empty means "leave the writer's default alone". Measured on 11.14.0: a
	// retrieve accepts every handling type, which is why the clause is carried
	// here and refused on the activities that do not (see MDL076).
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariable    string            `json:"outputVariable"`
	Source            RetrieveSource    `json:"source,omitempty"`
}

func (RetrieveAction) isMicroflowAction() {}

// RetrieveSource represents the source for a retrieve action.
type RetrieveSource interface {
	isRetrieveSource()
}

// DatabaseRetrieveSource retrieves from the database.
type DatabaseRetrieveSource struct {
	model.BaseElement
	EntityID            model.ID    `json:"entityId"`
	EntityQualifiedName string      `json:"entityQualifiedName"` // BY_NAME_REFERENCE
	XPathConstraint     string      `json:"xPathConstraint,omitempty"`
	Range               *Range      `json:"range,omitempty"`
	Sorting             []*SortItem `json:"sorting,omitempty"`
}

func (DatabaseRetrieveSource) isRetrieveSource() {}

// AssociationRetrieveSource retrieves via association.
type AssociationRetrieveSource struct {
	model.BaseElement
	StartVariable            string   `json:"startVariable"`
	AssociationID            model.ID `json:"associationId"`
	AssociationQualifiedName string   `json:"associationQualifiedName,omitempty"` // BY_NAME_REFERENCE
}

func (AssociationRetrieveSource) isRetrieveSource() {}

// Range specifies a range for retrieval.
type Range struct {
	model.BaseElement
	RangeType RangeType `json:"rangeType"`
	Limit     string    `json:"limit,omitempty"`
	Offset    string    `json:"offset,omitempty"`
}

// RangeType represents the type of range.
type RangeType string

const (
	RangeTypeAll    RangeType = "All"
	RangeTypeFirst  RangeType = "First"
	RangeTypeCustom RangeType = "Custom"
)

// SortItem represents a sort specification.
type SortItem struct {
	model.BaseElement
	AttributeID            model.ID        `json:"attributeId"`
	AttributeQualifiedName string          `json:"attributeQualifiedName,omitempty"` // BY_NAME_REFERENCE: Module.Entity.Attribute
	EntityRefSteps         []EntityRefStep `json:"entityRefSteps,omitempty"`
	Direction              SortDirection   `json:"direction"`
}

type EntityRefStep struct {
	Association       string `json:"association,omitempty"`
	DestinationEntity string `json:"destinationEntity,omitempty"`
}

// SortDirection represents sort order.
type SortDirection string

const (
	SortDirectionAscending  SortDirection = "Ascending"
	SortDirectionDescending SortDirection = "Descending"
)

// AggregateListAction aggregates a list.
type AggregateListAction struct {
	model.BaseElement
	InputVariable          string            `json:"inputVariable"`
	OutputVariable         string            `json:"outputVariable"`
	Function               AggregateFunction `json:"function"`
	AttributeID            model.ID          `json:"attributeId,omitempty"`
	AttributeQualifiedName string            `json:"attributeQualifiedName,omitempty"` // BY_NAME_REFERENCE: Module.Entity.Attribute
	UseExpression          bool              `json:"useExpression,omitempty"`          // true when Expression is used instead of Attribute
	Expression             string            `json:"expression,omitempty"`             // Mendix expression string (when UseExpression=true)
	// ErrorHandlingType is the `on error` clause (mendixlabs/mxcli#1252), else
	// the flow flavour's default: Rollback in a microflow, Abort in a nanoflow,
	// where "Rollback" is CE6035 (mendixlabs/mxcli#591). Empty means the
	// writer's historical "Rollback".
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`

	// ReduceInitialValue and ReduceReturnType are what REDUCE folds from, and
	// the type it folds to. Studio Pro writes both on *every* AggregateAction it
	// stores, not only on Reduce: measured on the three reference activities in
	// ako/TestApp (Reduce, All, Any), where All and Any carry an empty initial
	// value and a Boolean return type even though Mendix's own reference guide
	// says a return type is "not applicable" to them. Carrying both here is what
	// keeps a stored Reduce from losing its fold on rewrite (#1004).
	ReduceInitialValue string   `json:"reduceInitialValue,omitempty"`
	ReduceReturnType   DataType `json:"reduceReturnType,omitempty"`
}

func (AggregateListAction) isMicroflowAction() {}

// AggregateFunction represents an aggregate function.
type AggregateFunction string

const (
	AggregateFunctionCount   AggregateFunction = "Count"
	AggregateFunctionSum     AggregateFunction = "Sum"
	AggregateFunctionAverage AggregateFunction = "Average"
	AggregateFunctionMin     AggregateFunction = "Minimum"
	AggregateFunctionMax     AggregateFunction = "Maximum"
	AggregateFunctionReduce  AggregateFunction = "Reduce"
	AggregateFunctionAll     AggregateFunction = "All"
	AggregateFunctionAny     AggregateFunction = "Any"
)

// AllAggregateFunctions is every value Mendix's AggregateFunction enumeration
// can hold. DESCRIBE used to render an aggregate by lowercasing whatever was
// stored, so each function Mendix added came back out as MDL the grammar could
// not read (#1004). Anything rendering or parsing these must cover this list.
var AllAggregateFunctions = []AggregateFunction{
	AggregateFunctionCount,
	AggregateFunctionSum,
	AggregateFunctionAverage,
	AggregateFunctionMin,
	AggregateFunctionMax,
	AggregateFunctionReduce,
	AggregateFunctionAll,
	AggregateFunctionAny,
}

// WritesReduceProperties reports whether Mendix stores
// ReduceInitialValueExpression and ReduceReturnDataType for this function.
//
// Measured true for Reduce, All and Any against Studio Pro reference documents
// (ako/TestApp): All and Any carry an empty initial value and a Boolean return
// type, so the two properties are not Reduce-only. No reference document exists
// for the five older functions, so mxcli writes the pair for those only when a
// stored document already carried it — inventing a key is the mistake that makes
// a document mxbuild accepts and Studio Pro cannot open.
func (f AggregateFunction) WritesReduceProperties() bool {
	switch f {
	case AggregateFunctionReduce, AggregateFunctionAll, AggregateFunctionAny:
		return true
	default:
		return false
	}
}

// ListOperationAction performs list operations.
type ListOperationAction struct {
	model.BaseElement
	Operation      ListOperation `json:"operation,omitempty"`
	OutputVariable string        `json:"outputVariable,omitempty"`
	// ErrorHandlingType is the `on error` clause (mendixlabs/mxcli#1252), else
	// the flow flavour's default: Rollback in a microflow, Abort in a nanoflow,
	// where "Rollback" is CE6035 (mendixlabs/mxcli#591). Empty means the
	// writer's historical "Rollback".
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (ListOperationAction) isMicroflowAction() {}

// ListOperation represents a list operation.
type ListOperation interface {
	isListOperation()
}

// HeadOperation gets the first element.
type HeadOperation struct {
	model.BaseElement
	ListVariable string `json:"listVariable"`
}

func (HeadOperation) isListOperation() {}

// TailOperation gets all but the first element.
type TailOperation struct {
	model.BaseElement
	ListVariable string `json:"listVariable"`
}

func (TailOperation) isListOperation() {}

// FindOperation finds an element.
type FindOperation struct {
	model.BaseElement
	ListVariable string `json:"listVariable"`
	Expression   string `json:"expression"`
}

func (FindOperation) isListOperation() {}

// FilterOperation filters a list.
type FilterOperation struct {
	model.BaseElement
	ListVariable string `json:"listVariable"`
	Expression   string `json:"expression"`
}

func (FilterOperation) isListOperation() {}

// SortOperation sorts a list.
type SortOperation struct {
	model.BaseElement
	ListVariable string      `json:"listVariable"`
	Sorting      []*SortItem `json:"sorting,omitempty"`
}

func (SortOperation) isListOperation() {}

// UnionOperation unions two lists.
type UnionOperation struct {
	model.BaseElement
	ListVariable1 string `json:"listVariable1"`
	ListVariable2 string `json:"listVariable2"`
}

func (UnionOperation) isListOperation() {}

// IntersectOperation intersects two lists.
type IntersectOperation struct {
	model.BaseElement
	ListVariable1 string `json:"listVariable1"`
	ListVariable2 string `json:"listVariable2"`
}

func (IntersectOperation) isListOperation() {}

// SubtractOperation subtracts one list from another.
type SubtractOperation struct {
	model.BaseElement
	ListVariable1 string `json:"listVariable1"`
	ListVariable2 string `json:"listVariable2"`
}

func (SubtractOperation) isListOperation() {}

// ContainsOperation checks if a list contains an object.
type ContainsOperation struct {
	model.BaseElement
	ListVariable   string `json:"listVariable"`
	ObjectVariable string `json:"objectVariable"`
}

func (ContainsOperation) isListOperation() {}

// EqualsOperation checks if two lists are equal.
type EqualsOperation struct {
	model.BaseElement
	ListVariable1 string `json:"listVariable1"`
	ListVariable2 string `json:"listVariable2"`
}

func (EqualsOperation) isListOperation() {}

// FindByAttributeOperation finds an element by attribute or association value.
type FindByAttributeOperation struct {
	model.BaseElement
	ListVariable string `json:"listVariable"`
	Attribute    string `json:"attribute,omitempty"`
	Association  string `json:"association,omitempty"`
	Expression   string `json:"expression"`
}

func (FindByAttributeOperation) isListOperation() {}

// FilterByAttributeOperation filters a list by attribute or association value.
type FilterByAttributeOperation struct {
	model.BaseElement
	ListVariable string `json:"listVariable"`
	Attribute    string `json:"attribute,omitempty"`
	Association  string `json:"association,omitempty"`
	Expression   string `json:"expression"`
}

func (FilterByAttributeOperation) isListOperation() {}

// ListRangeOperation gets a range of elements from a list.
type ListRangeOperation struct {
	model.BaseElement
	ListVariable     string `json:"listVariable"`
	LimitExpression  string `json:"limitExpression,omitempty"`
	OffsetExpression string `json:"offsetExpression,omitempty"`
}

func (ListRangeOperation) isListOperation() {}

// List Actions

// CreateListAction creates an empty list.
type CreateListAction struct {
	model.BaseElement
	EntityID            model.ID `json:"entityId,omitempty"`
	EntityQualifiedName string   `json:"entityQualifiedName,omitempty"`
	OutputVariable      string   `json:"outputVariable"`
	// ErrorHandlingType is the `on error` clause (mendixlabs/mxcli#1252), else
	// the flow flavour's default: Rollback in a microflow, Abort in a nanoflow,
	// where "Rollback" is CE6035 (mendixlabs/mxcli#591). Empty means the
	// writer's historical "Rollback".
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (CreateListAction) isMicroflowAction() {}

// ChangeListAction modifies a list (add, remove, clear, set).
type ChangeListAction struct {
	model.BaseElement
	ChangeVariable string         `json:"changeVariable"`
	Type           ChangeListType `json:"type"`
	Value          string         `json:"value,omitempty"`
	// ErrorHandlingType is the `on error` clause (mendixlabs/mxcli#1252), else
	// the flow flavour's default: Rollback in a microflow, Abort in a nanoflow,
	// where "Rollback" is CE6035 (mendixlabs/mxcli#591). Empty means the
	// writer's historical "Rollback".
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (ChangeListAction) isMicroflowAction() {}

// ChangeListType represents a list change operation.
type ChangeListType string

const (
	ChangeListTypeAdd    ChangeListType = "Add"
	ChangeListTypeClear  ChangeListType = "Clear"
	ChangeListTypeRemove ChangeListType = "Remove"
	ChangeListTypeSet    ChangeListType = "Set"
)

// Variable Actions

// CreateVariableAction creates a variable.
type CreateVariableAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	VariableName      string            `json:"variableName"`
	DataType          DataType          `json:"dataType,omitempty"`
	InitialValue      string            `json:"initialValue,omitempty"`
}

func (CreateVariableAction) isMicroflowAction() {}

// ChangeVariableAction changes a variable.
type ChangeVariableAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	VariableName      string            `json:"variableName"`
	Value             string            `json:"value"`
}

func (ChangeVariableAction) isMicroflowAction() {}

// CastAction casts an object to a more specific type.
type CastAction struct {
	model.BaseElement
	ObjectVariable string `json:"objectVariable"`
	OutputVariable string `json:"outputVariable"`
	// ErrorHandlingType is the `on error` clause (mendixlabs/mxcli#1252), else
	// the flow flavour's default: Rollback in a microflow, Abort in a nanoflow,
	// where "Rollback" is CE6035 (mendixlabs/mxcli#591). Empty means the
	// writer's historical "Rollback".
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (CastAction) isMicroflowAction() {}

// Client Actions

// ShowPageAction shows a page.
type ShowPageAction struct {
	model.BaseElement
	ErrorHandlingType     ErrorHandlingType       `json:"errorHandlingType,omitempty"`
	PageID                model.ID                `json:"pageId,omitempty"`
	PageName              string                  `json:"pageName,omitempty"` // Qualified name for BY_NAME_REFERENCE (e.g., "Module.PageName")
	FormSettingsID        model.ID                `json:"formSettingsId,omitempty"`
	PageSettings          *PageSettings           `json:"pageSettings,omitempty"`
	PassedObject          string                  `json:"passedObject,omitempty"`
	OverridePageTitle     *model.Text             `json:"overridePageTitle,omitempty"`
	PageParameterMappings []*PageParameterMapping `json:"pageParameterMappings,omitempty"`
	// NumberOfPagesToClose is the expression for how many pages to close before
	// the page opens; "" (Studio Pro's default) closes none (mendixlabs/mxcli#1617).
	NumberOfPagesToClose string `json:"numberOfPagesToClose,omitempty"`
}

func (ShowPageAction) isMicroflowAction() {}

// PageParameterMapping maps a page parameter to an argument.
type PageParameterMapping struct {
	model.BaseElement
	Parameter string `json:"parameter,omitempty"` // Parameter qualified name (Module.Page.ParameterName)
	Argument  string `json:"argument,omitempty"`  // Expression string
}

// PageSettings represents page display settings.
type PageSettings struct {
	model.BaseElement
	Location  PageLocation `json:"location"`
	ModalForm bool         `json:"modalForm"`
}

// PageLocation represents where a page is shown.
type PageLocation string

const (
	PageLocationContent PageLocation = "Content"
	PageLocationPopup   PageLocation = "Popup"
	PageLocationModal   PageLocation = "Modal"
)

// ShowHomePageAction shows the home page.
type ShowHomePageAction struct {
	model.BaseElement
	// ErrorHandlingType is empty unless the author wrote an `on error` clause:
	// the writer has never stored one here (mendixlabs/mxcli#1252).
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (ShowHomePageAction) isMicroflowAction() {}

// ClosePageAction closes the current page.
type ClosePageAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	NumberOfPages     int               `json:"numberOfPages"`
}

func (ClosePageAction) isMicroflowAction() {}

// ShowMessageAction shows a message to the user.
type ShowMessageAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	Template           *model.Text       `json:"template,omitempty"`
	Type               MessageType       `json:"type"`
	Blocking           bool              `json:"blocking"`
	TemplateParameters []string          `json:"templateParameters,omitempty"` // Expressions for {1}, {2}, etc.
}

func (ShowMessageAction) isMicroflowAction() {}

// MessageType represents the type of message.
type MessageType string

const (
	MessageTypeInformation MessageType = "Information"
	MessageTypeWarning     MessageType = "Warning"
	MessageTypeError       MessageType = "Error"
)

// MessageTypes lists the values of Microflows$ShowMessageType, in Studio Pro's order.
var MessageTypes = []MessageType{MessageTypeInformation, MessageTypeWarning, MessageTypeError}

// CanonicalMessageType matches s case-insensitively against the
// ShowMessageType values and returns the enumeration's own spelling.
// The stored value is case-sensitive: the runtime does not recognise "error"
// and shows an Information dialog instead (mendixlabs/mxcli#1280).
func CanonicalMessageType(s string) (MessageType, bool) {
	for _, t := range MessageTypes {
		if strings.EqualFold(s, string(t)) {
			return t, true
		}
	}
	return MessageType(s), false
}

// ValidationFeedbackAction shows validation feedback.
type ValidationFeedbackAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	ObjectVariable     string            `json:"objectVariable"`
	AttributeName      string            `json:"attributeName,omitempty"`   // BY_NAME_REFERENCE (e.g., "Module.Entity.Attribute")
	AssociationName    string            `json:"associationName,omitempty"` // BY_NAME_REFERENCE (e.g., "Module.AssociationName")
	AttributeID        model.ID          `json:"attributeId,omitempty"`     // Deprecated: use AttributeName
	AssociationID      model.ID          `json:"associationId,omitempty"`   // Deprecated: use AssociationName
	Template           *model.Text       `json:"template,omitempty"`
	TemplateParameters []string          `json:"templateParameters,omitempty"` // Expressions for {1}, {2}, etc. placeholders
}

func (ValidationFeedbackAction) isMicroflowAction() {}

// DownloadFileAction downloads a file.
type DownloadFileAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	FileDocument      string            `json:"fileDocument"`
	ShowInBrowser     bool              `json:"showInBrowser"`
}

func (DownloadFileAction) isMicroflowAction() {}

// MLModelCallAction calls a machine learning model through its ML model
// mapping document (Studio Pro's "Call ML model"; Microflows$MLModelCallAction,
// 9.18+): the mapping's input entity object goes in, an object of its output
// entity comes out (ako/mxcli#2623).
type MLModelCallAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	MappingDocument   string            `json:"mlMappingDocument"` // qualified name of the MLMappings$MLMappingDocument
	InputVariable     string            `json:"inputVariableName"`
	OutputVariable    string            `json:"variableName"`
}

func (MLModelCallAction) isMicroflowAction() {}

// CounterMeterAction increments a metrics counter by Value (Studio Pro's
// "Counter"; Microflows$CounterMeterAction, 9.5+). Name, Value and the tag keys
// and values are Mendix expressions.
type CounterMeterAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	Name              string            `json:"name"`
	Description       string            `json:"description,omitempty"`
	Value             string            `json:"value"`
	Tags              []*MeterTag       `json:"tags,omitempty"`
}

func (CounterMeterAction) isMicroflowAction() {}

// IncrementCounterMeterAction increments a metrics counter by one (Studio Pro's
// "Increment Counter"; Microflows$IncrementCounterMeterAction, 9.5+).
type IncrementCounterMeterAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	Name              string            `json:"name"`
	Description       string            `json:"description,omitempty"`
	Tags              []*MeterTag       `json:"tags,omitempty"`
}

func (IncrementCounterMeterAction) isMicroflowAction() {}

// GaugeMeterAction sets a metrics gauge to Value (Studio Pro's "Gauge";
// Microflows$GaugeMeterAction, 9.5+).
type GaugeMeterAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	Name              string            `json:"name"`
	Description       string            `json:"description,omitempty"`
	Value             string            `json:"value"`
	Tags              []*MeterTag       `json:"tags,omitempty"`
}

func (GaugeMeterAction) isMicroflowAction() {}

// AssertAction is the Mendix 11.18 Assert activity (Microflows$AssertAction),
// the check a testflow reports to the runtime's test runner. Expression is the
// boolean ActualExpression; FailureMessage is the FailureMessageTemplate, a
// Microflows$StringTemplate like a log message's.
type AssertAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	Expression        string            `json:"expression"`
	FailureMessage    EmailTemplate     `json:"failureMessage"`
}

func (AssertAction) isMicroflowAction() {}

// GetAuthenticationDataAction is the Mendix 11.18 Get Authentication Data
// activity (Authentication$GetAuthenticationDataAction — in the Authentication
// domain, not Microflows$). It reads an authentication document at runtime
// into an object of System.AuthenticationData. The generated metamodel has no
// type for it, so the backend reads and writes its keys directly.
type GetAuthenticationDataAction struct {
	model.BaseElement
	// Authentication is the document's qualified name (a by-name reference).
	Authentication    string            `json:"authentication"`
	OutputVariable    string            `json:"outputVariable"`
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (GetAuthenticationDataAction) isMicroflowAction() {}

// MeterTag is one tag of a metrics activity (Microflows$MeterTagMapping). Key
// and Value are both Mendix expressions: Studio Pro stores `'region'`, quoted.
type MeterTag struct {
	model.BaseElement
	Key   string `json:"key"`
	Value string `json:"value"`
}

// EmailSecurityType is the transport security of a Send Email action's SMTP
// connection. Values are the Mendix Model SDK's `SecurityType` enum.
type EmailSecurityType string

const (
	EmailSecurityNone EmailSecurityType = "None"
	EmailSecuritySSL  EmailSecurityType = "SSL"
	// EmailSecurityTLS is the platform default.
	EmailSecurityTLS EmailSecurityType = "TLS"
)

// DefaultEmailConnectionTimeout is EmailConnectionConfig.ConnectionTimeout's
// platform default, in milliseconds.
const DefaultEmailConnectionTimeout = 20000

// EmailTemplate is one Microflows$StringTemplate of a Send Email action: fixed
// text with {1}, {2}, … placeholders and one expression per placeholder.
type EmailTemplate struct {
	Text       string   `json:"text,omitempty"`
	Parameters []string `json:"parameters,omitempty"`
}

// EmailCustomHeader is one custom header line. Name and Value are plain
// strings, not expressions.
type EmailCustomHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SendEmailAction is the built-in Send Email activity (Microflows$SendEmailAction,
// Studio Pro 11.13+ beta): it sends mail over SMTP without the Email Connector
// module. The address, host, port and credential fields are microflow
// expressions; Attachment is a bare variable name (no `$`).
//
// It models the 11.13+ shape only — subject and bodies as string templates, and
// basic authentication or an authentication document. The reader leaves any other stored shape as an
// UnsupportedAction, so it can be described but never rewritten smaller.
type SendEmailAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`

	// Connection (Microflows$EmailConnectionConfig).
	From                string            `json:"from,omitempty"` // EmailId
	Host                string            `json:"host,omitempty"`
	Port                string            `json:"port,omitempty"`
	SecurityType        EmailSecurityType `json:"securityType,omitempty"`
	CheckServerIdentity bool              `json:"checkServerIdentity,omitempty"`
	ConnectionTimeout   int               `json:"connectionTimeout,omitempty"`

	// Authentication (Microflows$BasicAuthConfig). UseAuthentication is false
	// when the action stores no authentication config.
	UseAuthentication bool   `json:"useAuthentication,omitempty"`
	Username          string `json:"username,omitempty"`
	Password          string `json:"password,omitempty"`
	// AuthenticationDocument names the authentication document the activity
	// authenticates with (Microflows$AuthenticationDocumentConfig, Mendix
	// 11.18; ako/mxcli#3230). Exclusive with UseAuthentication.
	AuthenticationDocument string `json:"authenticationDocument,omitempty"`

	// Message (Microflows$EmailMessage).
	To            string              `json:"to,omitempty"`
	Cc            string              `json:"cc,omitempty"`
	Bcc           string              `json:"bcc,omitempty"`
	Subject       EmailTemplate       `json:"subject"`
	BodyPlainText EmailTemplate       `json:"bodyPlainText"`
	BodyHTML      EmailTemplate       `json:"bodyHtml"`
	CustomHeaders []EmailCustomHeader `json:"customHeaders,omitempty"`
	Attachment    string              `json:"attachment,omitempty"`
}

func (SendEmailAction) isMicroflowAction() {}

// Integration Actions

// MicroflowCallAction calls another microflow.
type MicroflowCallAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	MicroflowCall      *MicroflowCall    `json:"microflowCall,omitempty"`
	ResultVariableName string            `json:"resultVariableName,omitempty"`
	UseReturnVariable  bool              `json:"useReturnVariable"`
}

func (MicroflowCallAction) isMicroflowAction() {}

// NanoflowCallAction calls a nanoflow.
// NOTE: The BSON field name is OutputVariableName (not ResultVariableName as in
// MicroflowCallAction). This matches the generated metamodel in
// generated/metamodel/types.go (MicroflowsNanoflowCallAction).
type NanoflowCallAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	NanoflowCall       *NanoflowCall     `json:"nanoflowCall,omitempty"`
	OutputVariableName string            `json:"outputVariableName,omitempty"`
	UseReturnVariable  bool              `json:"useReturnVariable"`
}

func (NanoflowCallAction) isMicroflowAction() {}

// NanoflowCall represents a call to a nanoflow with its parameters.
type NanoflowCall struct {
	model.BaseElement
	Nanoflow          string                          `json:"nanoflow,omitempty"` // Qualified name string
	ParameterMappings []*NanoflowCallParameterMapping `json:"parameterMappings,omitempty"`
}

// NanoflowCallParameterMapping maps a parameter to an argument.
type NanoflowCallParameterMapping struct {
	model.BaseElement
	Parameter string `json:"parameter,omitempty"` // Parameter qualified name
	Argument  string `json:"argument,omitempty"`
}

// MicroflowCall represents a call to a microflow with its parameters.
type MicroflowCall struct {
	model.BaseElement
	Microflow         string                           `json:"microflow,omitempty"` // Qualified name string
	ParameterMappings []*MicroflowCallParameterMapping `json:"parameterMappings,omitempty"`
	QueueSettings     *QueueSettings                   `json:"queueSettings,omitempty"`
}

// QueueSettings binds a call activity to a task queue (Queues$QueueSettings).
//
// The load-bearing property is this element, NOT the call's sibling `Queue`
// string: measured on Mendix 11.13, a call carrying only `Queue` with
// QueueSettings null draws no complaint from mx check at all, while one carrying
// QueueSettings does (CE1613 when the named queue is missing). `generated/metamodel`
// — the arbiter — has no top-level `Queue` on either call type, only this.
//
// Retry is the stored Queues$QueueRetry as raw storage, so the rewrite guard can
// tell one is there even when it cannot be decoded (guard-don't-drop, ADR-0005).
// RetryPolicy is the same value decoded — set by the reader for the two retry
// types Mendix has, and by the builder for `in queue … retry …`
// (mendixlabs/mxcli#1729). The writer writes RetryPolicy; nil writes no retry.
type QueueSettings struct {
	model.BaseElement
	Queue       string      `json:"queue,omitempty"` // Qualified name of the Queues$Queue
	Retry       any         `json:"retry,omitempty"` // Stored Queues$QueueRetry, raw
	RetryPolicy *QueueRetry `json:"retryPolicy,omitempty"`
}

// Retry policy kinds: the two concrete Queues$QueueRetry types (Mendix 9.10+).
const (
	QueueRetryFixed       = "Fixed"       // Queues$QueueFixedRetry
	QueueRetryExponential = "Exponential" // Queues$QueueExponentialRetry
)

// QueueRetry is a queued call's retry policy. Fixed uses Interval; Exponential
// uses InitialInterval and MaximumInterval. IntervalType is the unit of all of
// them: Seconds, Minutes or Hours (Queues$IntervalType).
type QueueRetry struct {
	model.BaseElement
	Kind            string `json:"kind"`
	Retries         int    `json:"retries"`
	Interval        int    `json:"interval,omitempty"`
	InitialInterval int    `json:"initialInterval,omitempty"`
	MaximumInterval int    `json:"maximumInterval,omitempty"`
	IntervalType    string `json:"intervalType,omitempty"`
}

// MicroflowCallParameterMapping maps a parameter to an argument.
type MicroflowCallParameterMapping struct {
	model.BaseElement
	Parameter string `json:"parameter,omitempty"` // Parameter qualified name
	Argument  string `json:"argument,omitempty"`
}

// JavaActionCallAction calls a Java action.
type JavaActionCallAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType             `json:"errorHandlingType,omitempty"`
	JavaAction         string                        `json:"javaAction,omitempty"` // Qualified name string
	ParameterMappings  []*JavaActionParameterMapping `json:"parameterMappings,omitempty"`
	QueueSettings      *QueueSettings                `json:"queueSettings,omitempty"`
	ResultVariableName string                        `json:"resultVariableName,omitempty"`
	UseReturnVariable  bool                          `json:"useReturnVariable"`
}

func (JavaActionCallAction) isMicroflowAction() {}

// JavaScriptActionCallAction calls a JavaScript action.
type JavaScriptActionCallAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType                   `json:"errorHandlingType,omitempty"`
	JavaScriptAction   string                              `json:"javaScriptAction,omitempty"` // Qualified name string
	ParameterMappings  []*JavaScriptActionParameterMapping `json:"parameterMappings,omitempty"`
	OutputVariableName string                              `json:"outputVariableName,omitempty"`
	UseReturnVariable  bool                                `json:"useReturnVariable"`
}

func (JavaScriptActionCallAction) isMicroflowAction() {}

// JavaScriptActionParameterMapping maps a JavaScript action parameter.
type JavaScriptActionParameterMapping struct {
	model.BaseElement
	Parameter string                   `json:"parameter,omitempty"` // Parameter qualified name
	Value     CodeActionParameterValue `json:"value,omitempty"`
}

// JavaActionParameterMapping maps a Java action parameter.
type JavaActionParameterMapping struct {
	model.BaseElement
	Parameter string                   `json:"parameter,omitempty"` // Parameter qualified name
	Value     CodeActionParameterValue `json:"value,omitempty"`
}

// CodeActionParameterValue is the base interface for parameter values.
type CodeActionParameterValue interface {
	isCodeActionParameterValue()
}

// StringTemplateParameterValue is a string template parameter value.
type StringTemplateParameterValue struct {
	model.BaseElement
	TypedTemplate *TypedTemplate `json:"typedTemplate,omitempty"`
}

func (StringTemplateParameterValue) isCodeActionParameterValue() {}

// TypedTemplate represents a typed template with arguments: the value of a
// Java action parameter of type StringTemplate (Text or Sql). Text holds {1},
// {2}, … placeholders, one argument per placeholder.
type TypedTemplate struct {
	model.BaseElement
	Arguments []*TypedTemplateArgument `json:"arguments,omitempty"`
	Text      string                   `json:"text,omitempty"`
}

// TypedTemplateArgument is one {n} argument of a TypedTemplate
// (Microflows$PrimitiveTypedTemplateArgument): an expression and the type of
// its result, one of String, Integer, Decimal, Boolean, DateTime. mxbuild
// checks the expression against Type (CE0117 on a mismatch, and an absent Type
// reads as String); the runtime hands Type to the Java action with the value
// (ITemplateParameter.getParameterType).
type TypedTemplateArgument struct {
	model.BaseElement
	Expression string `json:"expression,omitempty"`
	Type       string `json:"type,omitempty"`
}

// CustomBlobDocumentCodeActionParameterValue is the document passed to a Java
// action parameter of a custom document type (CodeActions$
// CustomBlobDocumentParameterType, e.g. an agent-editor Agent): a by-name
// reference to the document, never an expression.
type CustomBlobDocumentCodeActionParameterValue struct {
	model.BaseElement
	CustomDocument string `json:"customDocument,omitempty"` // BY_NAME_REFERENCE: qualified document name
}

func (CustomBlobDocumentCodeActionParameterValue) isCodeActionParameterValue() {}

// ExpressionBasedCodeActionParameterValue is an expression-based parameter value.
type ExpressionBasedCodeActionParameterValue struct {
	model.BaseElement
	Expression string `json:"expression,omitempty"`
}

func (ExpressionBasedCodeActionParameterValue) isCodeActionParameterValue() {}

// BasicCodeActionParameterValue is a basic parameter value with an argument expression.
type BasicCodeActionParameterValue struct {
	model.BaseElement
	Argument string `json:"argument,omitempty"`
}

func (BasicCodeActionParameterValue) isCodeActionParameterValue() {}

// MicroflowParameterValue is a microflow reference passed to a Java action
// microflow parameter. An empty Microflow keeps Studio Pro's placeholder value.
type MicroflowParameterValue struct {
	model.BaseElement
	Microflow string `json:"microflow,omitempty"` // BY_NAME_REFERENCE: qualified microflow name
}

func (MicroflowParameterValue) isCodeActionParameterValue() {}

// NanoflowParameterValue is a nanoflow reference passed to a JavaScript
// action's Nanoflow-typed parameter (Nanoflows$NanoflowParameterValue). An
// empty Nanoflow is Studio Pro's "(none)" (ako/mxcli#2450).
type NanoflowParameterValue struct {
	model.BaseElement
	Nanoflow string `json:"nanoflow,omitempty"` // BY_NAME_REFERENCE: qualified nanoflow name
}

func (NanoflowParameterValue) isCodeActionParameterValue() {}

// EntityTypeCodeActionParameterValue is an entity type passed at a call site for a type parameter.
type EntityTypeCodeActionParameterValue struct {
	model.BaseElement
	Entity string `json:"entity,omitempty"` // BY_NAME_REFERENCE: qualified entity name
}

func (EntityTypeCodeActionParameterValue) isCodeActionParameterValue() {}

// CallExternalAction calls an external action on a consumed OData service.
type CallExternalAction struct {
	model.BaseElement
	ErrorHandlingType    ErrorHandlingType                 `json:"errorHandlingType,omitempty"`
	ConsumedODataService string                            `json:"consumedODataService,omitempty"` // BY_NAME reference
	Name                 string                            `json:"name,omitempty"`                 // External action name
	ParameterMappings    []*ExternalActionParameterMapping `json:"parameterMappings,omitempty"`
	ResultVariableName   string                            `json:"resultVariableName,omitempty"`
	UseReturnVariable    bool                              `json:"useReturnVariable"`
	// ResultDataType is the Mendix kind name ("Boolean", "String", "Integer",
	// "Decimal", "DateTime", "Void", "Object", "List") of the action's return
	// type, resolved from the consumed service's cached $metadata at write
	// time. If empty, the writer omits VariableDataType from BSON — which
	// triggers Mendix's CE7269 "return type has changed" when the schema
	// declares any return type.
	ResultDataType string `json:"resultDataType,omitempty"`
	// ResultEntity is the qualified name of the external entity a returned
	// object or list is typed on. Required when ResultDataType is "Object" or
	// "List" — DataTypes$ObjectType and DataTypes$ListType both store an
	// Entity, and one without it is as unaligned as no type at all. Empty for
	// every primitive kind.
	ResultEntity string `json:"resultEntity,omitempty"`
}

func (CallExternalAction) isMicroflowAction() {}

// ExternalActionParameterMapping maps a parameter for an external action call.
type ExternalActionParameterMapping struct {
	model.BaseElement
	ParameterName string `json:"parameterName,omitempty"`
	Argument      string `json:"argument,omitempty"` // Expression
	CanBeEmpty    bool   `json:"canBeEmpty,omitempty"`
	// ParameterDataType / ParameterEntity type the parameter, resolved from the
	// consumed service's cached $metadata, and are written as the mapping's
	// ParameterType sub-document. generated/metamodel declares ParameterType
	// WITHOUT omitempty — it is not optional — and omitting it is CE7252 "the
	// parameters for remote action '<x>' have changed" plus a CE0117
	// "Error(s) in expression" per argument, because an argument cannot be
	// type-checked against a parameter that has no type (mendixlabs/mxcli#1020).
	ParameterDataType string `json:"parameterDataType,omitempty"`
	ParameterEntity   string `json:"parameterEntity,omitempty"`
	// IncludedAssociations is Studio Pro's "Associations to include" for an
	// object parameter: the associations whose objects are sent with it in the
	// OData request. It is a tree, not a flag — an association ticked under
	// another is stored nested in it. Without it the request carries only the
	// object's own attributes (#1914).
	IncludedAssociations []*IncludedAssociation `json:"includedAssociations,omitempty"`
}

// IncludedAssociation is one ticked association under an external action
// parameter (Microflows$IncludedAssociation).
type IncludedAssociation struct {
	model.BaseElement
	Association string `json:"association,omitempty"` // BY_NAME reference
	// IsParent is true when the object on this side of the tree is the
	// association's owner (its ParentPointer, the FROM entity).
	IsParent             bool                   `json:"isParent,omitempty"`
	IncludedAssociations []*IncludedAssociation `json:"includedAssociations,omitempty"`
}

// WebServiceCallAction calls a web service.
type WebServiceCallAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	RawBSON           []byte            `json:"-"`
	ServiceID         model.ID          `json:"serviceId,omitempty"`
	// ServiceName is the WSDL <wsdl:service name=…>, which is NOT the local
	// part of ServiceID's qualified name — Mendix stores both and resolves the
	// operation within this one. Resolved from the imported service document by
	// the executor (see resolveWebServiceName); empty means it could not be
	// established, and the writers fall back to deriving it from ServiceID.
	ServiceName   string `json:"serviceName,omitempty"`
	OperationName string `json:"operationName,omitempty"`
	// Arguments binds the operation's parameters — Mendix's
	// Microflows$SimpleRequestHandling. Mutually exclusive with SendMappingID:
	// a call stores ONE RequestBodyHandling, and the executor refuses a
	// statement that asks for both.
	Arguments     []WebServiceArgument `json:"arguments,omitempty"`
	SendMappingID model.ID             `json:"sendMappingId,omitempty"`
	// SendMappingVariable is the variable the send mapping maps FROM
	// (MappingRequestHandling.MappingVariableName). An export mapping always
	// maps an object, so a send mapping without it is incomplete.
	SendMappingVariable string `json:"sendMappingVariable,omitempty"`
	// SendMappingContentType is the stored ContentType of a send mapping,
	// carried through a rewrite rather than normalised. Studio Pro wrote "Json"
	// on the one reference document available (ako/TestApp Clients.SaveOrder),
	// which is surprising on an XML protocol and is why this is preserved
	// rather than derived. Empty means "write the default".
	SendMappingContentType string   `json:"sendMappingContentType,omitempty"`
	ReceiveMappingID       model.ID `json:"receiveMappingId,omitempty"`
	OutputVariable         string   `json:"outputVariable,omitempty"`
	UseReturnVariable      bool     `json:"useReturnVariable"`
	TimeoutExpression      string   `json:"timeoutExpression,omitempty"`
	// UseRequestTimeOut is the stored "Use a timeout" toggle. Read-only: the
	// writers always store true, and a call stored with false is carried as
	// RawBSON, so this field is what the catalog reports, not what is written.
	UseRequestTimeOut bool `json:"useRequestTimeOut,omitempty"`
	// ResultEntity is the qualified entity the RECEIVE mapping produces, which
	// Mendix stores as the call's result VariableType. Resolved from the mapping
	// document by the executor; empty means it could not be established and the
	// writers keep DataTypes$VoidType.
	ResultEntity string `json:"resultEntity,omitempty"`
}

func (WebServiceCallAction) isMicroflowAction() {}

// WebServiceArgument binds one SOAP operation parameter to an expression —
// a Microflows$WebServiceOperationSimpleParameterMapping.
//
// Name is the bare parameter name as MDL spells it ("OrderId"). Path is the
// stored ParameterPath, which is the operation's escaped RequestBodyElementName
// plus "|" plus the name ("http%3A//www.example.com/:GetOrder|OrderId"). The
// executor derives Path from the operation document; a Path that could not be
// established stays empty and the call is refused rather than written with a
// fabricated one, since a wrong path reproduces CE0178 with different text in it.
type WebServiceArgument struct {
	Name       string `json:"name"`
	Path       string `json:"path,omitempty"`
	Expression string `json:"expression,omitempty"`
	// Checked mirrors the stored IsChecked. Both reference mappings carry true
	// and no false has been observed, so it defaults to true on a fresh write
	// and is preserved on a rewrite rather than normalised.
	Checked bool `json:"checked"`
}

// RestCallAction calls a REST service.
type RestCallAction struct {
	model.BaseElement
	HttpConfiguration *HttpConfiguration `json:"httpConfiguration,omitempty"`
	RequestHandling   RequestHandling    `json:"requestHandling,omitempty"`
	ResultHandling    ResultHandling     `json:"resultHandling,omitempty"`
	ErrorHandling     *ErrorHandling     `json:"errorHandling,omitempty"`
	ErrorHandlingType ErrorHandlingType  `json:"errorHandlingType,omitempty"`
	OutputVariable    string             `json:"outputVariable,omitempty"`
	UseReturnVariable bool               `json:"useReturnVariable"`
	// UseRequestTimeOut is Studio Pro's "Use a timeout" toggle. Stored as
	// UseRequestTimeOut; TimeoutExpression (stored TimeOutExpression) holds the
	// number of seconds as an expression, e.g. "300".
	UseRequestTimeOut bool   `json:"useRequestTimeOut,omitempty"`
	TimeoutExpression string `json:"timeoutExpression,omitempty"`
}

func (RestCallAction) isMicroflowAction() {}

// RestOperationCallAction calls a consumed REST service operation.
// BSON type: Microflows$RestOperationCallAction
type RestOperationCallAction struct {
	model.BaseElement
	ErrorHandlingType      ErrorHandlingType            `json:"errorHandlingType,omitempty"`
	Operation              string                       `json:"operation,omitempty"`              // BY_NAME: Module.Service.Operation
	OutputVariable         *RestOutputVar               `json:"outputVariable,omitempty"`         // null or Microflows$OutputVariable
	BodyVariable           *RestBodyVar                 `json:"bodyVariable,omitempty"`           // null or nested object
	ParameterMappings      []*RestParameterMapping      `json:"parameterMappings,omitempty"`      // path parameter bindings
	QueryParameterMappings []*RestQueryParameterMapping `json:"queryParameterMappings,omitempty"` // query parameter bindings
	// BaseUrlParameterMapping sets the base URL of a service whose base URL is
	// Dynamic (its BaseUrlParameter): Parameter is Module.Service.baseUrl
	// (ako/mxcli#2971). Nil is BSON null.
	BaseUrlParameterMapping *RestParameterMapping `json:"baseUrlParameterMapping,omitempty"`
}

// RestParameterMapping maps an operation path parameter to a Mendix expression.
type RestParameterMapping struct {
	Parameter string `json:"parameter"` // fully qualified: Module.Client.Op.paramName
	Value     string `json:"value"`     // Mendix expression
}

// RestQueryParameterMapping maps an operation query parameter to a Mendix expression.
type RestQueryParameterMapping struct {
	Parameter string `json:"parameter"` // fully qualified: Module.Client.Op.paramName
	Value     string `json:"value"`     // Mendix expression
	Included  string `json:"included"`  // "Yes" or "No"
}

func (RestOperationCallAction) isMicroflowAction() {}

// RestOutputVar represents Microflows$OutputVariable in a REST operation call.
type RestOutputVar struct {
	model.BaseElement
	VariableName string `json:"variableName,omitempty"`
}

// RestBodyVar represents the body variable in a REST operation call.
type RestBodyVar struct {
	model.BaseElement
	VariableName string `json:"variableName,omitempty"`
}

// HttpConfiguration represents HTTP configuration for a REST call.
type HttpConfiguration struct {
	model.BaseElement
	HttpMethod        HttpMethod    `json:"httpMethod"`
	LocationTemplate  string        `json:"locationTemplate,omitempty"`
	LocationParams    []string      `json:"locationParams,omitempty"` // Expression parameters for URL template
	CustomLocation    string        `json:"customLocation,omitempty"`
	CustomHeaders     []*HttpHeader `json:"customHeaders,omitempty"`
	UseAuthentication bool          `json:"useAuthentication,omitempty"`
	Username          string        `json:"username,omitempty"`
	Password          string        `json:"password,omitempty"`
}

// HttpMethod represents an HTTP method.
type HttpMethod string

const (
	HttpMethodGet    HttpMethod = "Get"
	HttpMethodPost   HttpMethod = "Post"
	HttpMethodPut    HttpMethod = "Put"
	HttpMethodPatch  HttpMethod = "Patch"
	HttpMethodDelete HttpMethod = "Delete"
)

// HttpHeader represents an HTTP header.
type HttpHeader struct {
	model.BaseElement
	Name  string `json:"name"`
	Value string `json:"value"`
}

// RequestHandling represents how a request is handled.
type RequestHandling interface {
	isRequestHandling()
}

// SimpleRequestHandling represents simple request handling.
type SimpleRequestHandling struct {
	model.BaseElement
	ParameterEntityID model.ID `json:"parameterEntityId,omitempty"`
}

func (SimpleRequestHandling) isRequestHandling() {}

// MappingRequestHandling uses an export mapping.
type MappingRequestHandling struct {
	model.BaseElement
	MappingID         model.ID `json:"mappingId"`
	ContentType       string   `json:"contentType,omitempty"`
	ParameterVariable string   `json:"parameterVariable,omitempty"`
}

func (MappingRequestHandling) isRequestHandling() {}

// CustomRequestHandling uses a custom body.
type CustomRequestHandling struct {
	model.BaseElement
	Template       string   `json:"template,omitempty"`
	TemplateParams []string `json:"templateParams,omitempty"`
}

func (CustomRequestHandling) isRequestHandling() {}

// BinaryRequestHandling uses a binary expression.
type BinaryRequestHandling struct {
	model.BaseElement
	Expression string `json:"expression,omitempty"`
}

func (BinaryRequestHandling) isRequestHandling() {}

// FormDataRequestHandling uses form data.
type FormDataRequestHandling struct {
	model.BaseElement
}

func (FormDataRequestHandling) isRequestHandling() {}

// ResultHandling represents how a result is handled.
type ResultHandling interface {
	isResultHandling()
}

// ResultHandlingNone represents no result handling.
type ResultHandlingNone struct {
	model.BaseElement
}

func (ResultHandlingNone) isResultHandling() {}

// ResultHandlingString returns the result as a string.
type ResultHandlingString struct {
	model.BaseElement
	VariableName string `json:"variableName,omitempty"`
}

func (ResultHandlingString) isResultHandling() {}

// ResultHandlingHttpResponse returns the result as an HttpResponse object.
type ResultHandlingHttpResponse struct {
	model.BaseElement
	VariableName string `json:"variableName,omitempty"`
}

func (ResultHandlingHttpResponse) isResultHandling() {}

// ResultHandlingFileDocument stores the response in a file document.
//
// EntityRef is always a SPECIALIZATION of System.FileDocument, never the base:
// Mendix rejects `System.FileDocument` itself as a return type with CE0362,
// while CE1540 permits FileDocument to be specialized (unlike HttpResponse,
// which cannot be — so there is no matching field on ResultHandlingHttpResponse).
type ResultHandlingFileDocument struct {
	model.BaseElement
	VariableName string `json:"variableName,omitempty"`
	EntityRef    string `json:"entityRef,omitempty"` // qualified name, e.g. MyModule.MyFile
}

func (ResultHandlingFileDocument) isResultHandling() {}

// ResultHandlingMapping uses an import mapping.
type ResultHandlingMapping struct {
	model.BaseElement
	MappingID             model.ID `json:"mappingId"`
	ResultEntityID        model.ID `json:"resultEntityId,omitempty"`
	ResultVariable        string   `json:"resultVariable,omitempty"`
	SingleObject          bool     `json:"singleObject,omitempty"` // true when mapping returns a single object (not a list)
	ForceSingleOccurrence *bool    `json:"forceSingleOccurrence,omitempty"`

	// RangeSingleObject is the RANGE's own First flag, independent of
	// SingleObject (which decides the result VARIABLE's type). The two are
	// separate axes in Mendix: the blank app's FeedbackModule ships an activity
	// with Range=ConstantRange{SingleObject:false} — "All" — bound to an
	// ObjectType variable, because the mapping itself returns one object.
	// Conflating them makes an explicit All on such a mapping write a ListType
	// variable, which mxbuild rejects with CE0243. nil = follow SingleObject,
	// which is what every caller did before #881.
	RangeSingleObject *bool `json:"rangeSingleObject,omitempty"`

	// Custom range. When either is set the activity stores a
	// Microflows$CustomRange instead of a ConstantRange — the "Custom" setting in
	// Studio Pro's Range dropdown, which mxcli could not represent at all before
	// #881 (it always wrote a ConstantRange, so a limit was unauthorable rather
	// than merely undescribed).
	LimitExpression  string `json:"limitExpression,omitempty"`
	OffsetExpression string `json:"offsetExpression,omitempty"`

	// ContentType is the ImportMappingCall's "Json" or "Xml", which follows the
	// mapping's source: XML for an XML schema or a web service operation. A
	// constant "Json" made mx check refuse a web-service mapping with "The
	// selected import mapping cannot handle content type JSON"
	// (mendixlabs/mxcli#1232). Empty writes "Json".
	ContentType string `json:"contentType,omitempty"`

	// ParameterVariable is the variable holding the mapping's input object,
	// ImportMappingCall.ParameterVariableName; empty for a mapping without one.
	// Commit is the call's Yes / YesWithoutEvents / No; empty writes
	// YesWithoutEvents. MDL could say neither before ako/mxcli#1681.
	ParameterVariable string `json:"parameterVariable,omitempty"`
	Commit            string `json:"commit,omitempty"`

	// ResultType is the stored result VariableType's $Type, "" when none is
	// stored. Read only: it tells a stored activity Mendix cannot load (an
	// object or list type naming no entity, mendixlabs/mxcli#1418) from one that
	// stores no result at all.
	ResultType string `json:"resultType,omitempty"`
}

func (ResultHandlingMapping) isResultHandling() {}

// ErrorHandling represents error handling configuration.
type ErrorHandling struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType"`
}

// LogMessageAction logs a message.
type LogMessageAction struct {
	model.BaseElement
	ErrorHandlingType     ErrorHandlingType `json:"errorHandlingType,omitempty"`
	LogLevel              LogLevel          `json:"logLevel"`
	LogNodeName           string            `json:"logNodeName,omitempty"`
	MessageTemplate       *model.Text       `json:"messageTemplate,omitempty"`
	TemplateParameters    []string          `json:"templateParameters,omitempty"` // Expressions for {1}, {2}, etc. placeholders
	IncludeLastStackTrace bool              `json:"includeLastStackTrace"`
}

func (LogMessageAction) isMicroflowAction() {}

// LogLevel represents a log level.
type LogLevel string

const (
	LogLevelTrace    LogLevel = "Trace"
	LogLevelDebug    LogLevel = "Debug"
	LogLevelInfo     LogLevel = "Info"
	LogLevelWarning  LogLevel = "Warning"
	LogLevelError    LogLevel = "Error"
	LogLevelCritical LogLevel = "Critical"
)

// ImportMappingCallAction calls an import mapping.
type ImportMappingCallAction struct {
	model.BaseElement
	MappingID      model.ID `json:"mappingId"`
	SourceVariable string   `json:"sourceVariable,omitempty"`
	OutputVariable string   `json:"outputVariable,omitempty"`
	ContentType    string   `json:"contentType,omitempty"`
}

func (ImportMappingCallAction) isMicroflowAction() {}

// ExportMappingCallAction calls an export mapping.
type ExportMappingCallAction struct {
	model.BaseElement
	MappingID      model.ID `json:"mappingId"`
	SourceVariable string   `json:"sourceVariable,omitempty"`
	OutputVariable string   `json:"outputVariable,omitempty"`
	ContentType    string   `json:"contentType,omitempty"`
}

func (ExportMappingCallAction) isMicroflowAction() {}

// ExecuteDatabaseQueryAction represents a DatabaseConnector$ExecuteDatabaseQueryAction.
// Used for executing queries against external databases via the Database Connector.
type ExecuteDatabaseQueryAction struct {
	model.BaseElement
	ErrorHandlingType           ErrorHandlingType                     `json:"errorHandlingType,omitempty"`
	OutputVariableName          string                                `json:"outputVariableName,omitempty"`
	Query                       string                                `json:"query,omitempty"`        // BY_NAME ref: "Module.Connection.QueryName"
	DynamicQuery                string                                `json:"dynamicQuery,omitempty"` // Raw SQL expression (overrides Query)
	ParameterMappings           []*DatabaseQueryParameterMapping      `json:"parameterMappings,omitempty"`
	ConnectionParameterMappings []*DatabaseConnectionParameterMapping `json:"connectionParameterMappings,omitempty"`
}

func (ExecuteDatabaseQueryAction) isMicroflowAction() {}

// DatabaseQueryParameterMapping maps a query parameter to a microflow expression.
type DatabaseQueryParameterMapping struct {
	model.BaseElement
	ParameterName string `json:"parameterName"`
	Value         string `json:"value"` // Microflow expression
}

// DatabaseConnectionParameterMapping maps a connection parameter to a value.
type DatabaseConnectionParameterMapping struct {
	model.BaseElement
	ParameterName string `json:"parameterName"`
	Value         string `json:"value"`
}

// ImportXmlAction applies an import mapping to a string variable (JSON/XML content)
// to produce entity objects. BSON type: Microflows$ImportXmlAction
type ImportXmlAction struct {
	model.BaseElement
	ErrorHandlingType    ErrorHandlingType      `json:"errorHandlingType,omitempty"`
	IsValidationRequired bool                   `json:"isValidationRequired,omitempty"`
	XmlDocumentVariable  string                 `json:"xmlDocumentVariable,omitempty"` // source string variable
	ResultHandling       *ResultHandlingMapping `json:"resultHandling,omitempty"`      // mapping ref + output variable
}

func (ImportXmlAction) isMicroflowAction() {}

// ExportXmlAction applies an export mapping to an entity object to produce a string.
// BSON type: Microflows$ExportXmlAction
type ExportXmlAction struct {
	model.BaseElement
	ErrorHandlingType    ErrorHandlingType       `json:"errorHandlingType,omitempty"`
	IsValidationRequired bool                    `json:"isValidationRequired,omitempty"`
	OutputVariable       string                  `json:"outputVariable,omitempty"` // result string variable
	RequestHandling      *MappingRequestHandling `json:"requestHandling,omitempty"`
}

func (ExportXmlAction) isMicroflowAction() {}

// TransformJsonAction applies a data transformer (JSLT/XSLT) to a JSON string.
// BSON type: Microflows$TransformJsonAction
type TransformJsonAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	InputVariableName  string            `json:"inputVariableName"`  // source JSON string variable (without $)
	OutputVariableName string            `json:"outputVariableName"` // result JSON string variable (without $)
	Transformation     string            `json:"transformation"`     // qualified name of DataTransformer
}

func (TransformJsonAction) isMicroflowAction() {}

// UnknownAction represents an action type that is not yet implemented.
// It stores the type name for debugging purposes.
type UnknownAction struct {
	model.BaseElement
	TypeName string `json:"typeName,omitempty"`
}

func (UnknownAction) isMicroflowAction() {}

// ============================================================================
// Workflow Microflow Actions
// ============================================================================

// WorkflowCallAction calls (starts) a workflow from a microflow.
type WorkflowCallAction struct {
	model.BaseElement
	ErrorHandlingType       ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName      string            `json:"outputVariableName,omitempty"`
	UseReturnVariable       bool              `json:"useReturnVariable"`
	Workflow                string            `json:"workflow,omitempty"` // BY_NAME_REFERENCE
	WorkflowContextVariable string            `json:"workflowContextVariable,omitempty"`
}

func (WorkflowCallAction) isMicroflowAction() {}

// GetWorkflowDataAction gets the typed context entity from a workflow instance.
type GetWorkflowDataAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName string            `json:"outputVariableName,omitempty"`
	Workflow           string            `json:"workflow,omitempty"` // BY_NAME_REFERENCE
	WorkflowVariable   string            `json:"workflowVariable,omitempty"`
}

func (GetWorkflowDataAction) isMicroflowAction() {}

// GetWorkflowsAction gets workflow instances for a context object.
type GetWorkflowsAction struct {
	model.BaseElement
	ErrorHandlingType           ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName          string            `json:"outputVariableName,omitempty"`
	WorkflowContextVariableName string            `json:"workflowContextVariableName,omitempty"`
}

func (GetWorkflowsAction) isMicroflowAction() {}

// GetWorkflowActivityRecordsAction gets activity records for a workflow.
type GetWorkflowActivityRecordsAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName string            `json:"outputVariableName,omitempty"`
	WorkflowVariable   string            `json:"workflowVariable,omitempty"`
}

func (GetWorkflowActivityRecordsAction) isMicroflowAction() {}

// GenerateJumpToOptionsAction builds the jump-to options of a workflow
// instance: a System.WorkflowJumpToDetails object listing the activities the
// workflow can be moved to (Mendix 9.14+, ako/mxcli#2703).
type GenerateJumpToOptionsAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName string            `json:"outputVariableName,omitempty"`
	WorkflowVariable   string            `json:"workflowVariable,omitempty"`
}

func (GenerateJumpToOptionsAction) isMicroflowAction() {}

// ApplyJumpToOptionAction moves a workflow instance to the activity chosen in
// a System.WorkflowJumpToDetails object (Mendix 9.15+, ako/mxcli#2703).
type ApplyJumpToOptionAction struct {
	model.BaseElement
	ErrorHandlingType             ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName            string            `json:"outputVariableName,omitempty"`
	WorkflowJumpToDetailsVariable string            `json:"workflowJumpToDetailsVariable,omitempty"`
}

func (ApplyJumpToOptionAction) isMicroflowAction() {}

// WorkflowOperationAction performs a workflow operation.
type WorkflowOperationAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	Operation         WorkflowOperation `json:"operation"`
}

func (WorkflowOperationAction) isMicroflowAction() {}

// WorkflowOperation is the interface for polymorphic workflow operations.
type WorkflowOperation interface {
	isWorkflowOperation()
}

// AbortOperation aborts a workflow with a reason. The reason is a
// Microflows$StringTemplate: Reason is its text, with {n} placeholders, and
// ReasonParameters holds the expression for each {n}, in order.
type AbortOperation struct {
	model.BaseElement
	Reason           string   `json:"reason,omitempty"`
	ReasonParameters []string `json:"reasonParameters,omitempty"`
	WorkflowVariable string   `json:"workflowVariable,omitempty"`
}

func (AbortOperation) isWorkflowOperation() {}

// ContinueOperation continues a workflow.
type ContinueOperation struct {
	model.BaseElement
	WorkflowVariable string `json:"workflowVariable,omitempty"`
}

func (ContinueOperation) isWorkflowOperation() {}

// PauseOperation pauses a workflow.
type PauseOperation struct {
	model.BaseElement
	WorkflowVariable string `json:"workflowVariable,omitempty"`
}

func (PauseOperation) isWorkflowOperation() {}

// RestartOperation restarts a workflow.
type RestartOperation struct {
	model.BaseElement
	WorkflowVariable string `json:"workflowVariable,omitempty"`
}

func (RestartOperation) isWorkflowOperation() {}

// RetryOperation retries a failed workflow activity.
type RetryOperation struct {
	model.BaseElement
	WorkflowVariable string `json:"workflowVariable,omitempty"`
}

func (RetryOperation) isWorkflowOperation() {}

// UnpauseOperation resumes a paused workflow.
type UnpauseOperation struct {
	model.BaseElement
	WorkflowVariable string `json:"workflowVariable,omitempty"`
}

func (UnpauseOperation) isWorkflowOperation() {}

// SetTaskOutcomeAction sets a user task outcome programmatically.
type SetTaskOutcomeAction struct {
	model.BaseElement
	ErrorHandlingType    ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutcomeValue         string            `json:"outcomeValue,omitempty"`
	WorkflowTaskVariable string            `json:"workflowTaskVariable,omitempty"`
}

func (SetTaskOutcomeAction) isMicroflowAction() {}

// OpenUserTaskAction opens a user task page.
type OpenUserTaskAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	UserTaskVariable  string            `json:"userTaskVariable,omitempty"`
}

func (OpenUserTaskAction) isMicroflowAction() {}

// NotifyWorkflowAction notifies/wakes a waiting workflow.
type NotifyWorkflowAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName string            `json:"outputVariableName,omitempty"`
	WorkflowVariable   string            `json:"workflowVariable,omitempty"`
	// Target is what the action notifies, Mendix 11.7+. nil when none is stored —
	// which the build refuses (CE0166).
	Target *NotifyTarget `json:"target,omitempty"`
	// Activity is the target before Mendix 11.7: a wait-for-notification activity
	// by qualified name (Module.Workflow.Name).
	Activity string `json:"activity,omitempty"`
}

func (NotifyWorkflowAction) isMicroflowAction() {}

// ActivateAdHocSubProcessActivityAction starts the flow of an ad-hoc
// sub-process whose first activity it names (Mendix 11.18, beta;
// ako/mxcli#3229). Studio Pro stores the target as a
// Workflows$AdHocSubProcessWorkflowActivityTarget holding the activity's
// qualified name, Module.Workflow.Activity.
type ActivateAdHocSubProcessActivityAction struct {
	model.BaseElement
	ErrorHandlingType  ErrorHandlingType `json:"errorHandlingType,omitempty"`
	OutputVariableName string            `json:"outputVariableName,omitempty"`
	WorkflowVariable   string            `json:"workflowVariable,omitempty"`
	// TargetActivity is the activity's qualified name; "" when none is stored.
	TargetActivity string `json:"targetActivity,omitempty"`
}

func (ActivateAdHocSubProcessActivityAction) isMicroflowAction() {}

// NotifyTarget is a notify action's NotifyTarget: the workflow element it reaches.
type NotifyTarget struct {
	// TypeName is the stored $Type, e.g. "Workflows$NotifyNotificationActivityTarget".
	TypeName string `json:"typeName"`
	// Name is the element's qualified name, Module.Workflow.ElementName.
	Name string `json:"name"`
}

// NotifyBoundaryEventTargetType is the one target type that names its element
// under BoundaryEvent rather than Activity.
const NotifyBoundaryEventTargetType = "Workflows$NotifyNotificationBoundaryEventTarget"

// Key returns the stored key that holds the element's name.
func (t *NotifyTarget) Key() string {
	if t.TypeName == NotifyBoundaryEventTargetType {
		return "BoundaryEvent"
	}
	return "Activity"
}

// OpenWorkflowAction opens the workflow admin page.
type OpenWorkflowAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	WorkflowVariable  string            `json:"workflowVariable,omitempty"`
}

func (OpenWorkflowAction) isMicroflowAction() {}

// LockWorkflowAction locks/pauses workflows.
type LockWorkflowAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
	PauseAllWorkflows bool              `json:"pauseAllWorkflows,omitempty"`
	Workflow          string            `json:"workflow,omitempty"` // BY_NAME_REFERENCE
	WorkflowVariable  string            `json:"workflowVariable,omitempty"`
}

func (LockWorkflowAction) isMicroflowAction() {}

// UnlockWorkflowAction unlocks/resumes paused workflows.
type UnlockWorkflowAction struct {
	model.BaseElement
	ErrorHandlingType        ErrorHandlingType `json:"errorHandlingType,omitempty"`
	ResumeAllPausedWorkflows bool              `json:"resumeAllPausedWorkflows,omitempty"`
	Workflow                 string            `json:"workflow,omitempty"` // BY_NAME_REFERENCE
	WorkflowVariable         string            `json:"workflowVariable,omitempty"`
}

func (UnlockWorkflowAction) isMicroflowAction() {}

// SynchronizationType selects what a SYNCHRONIZE action sends to the server.
//
// Values are the ones the platform stores, taken from the Mendix Model SDK's
// `SynchronizationType` (mendixmodelsdk, gen/microflows) — NOT from Studio Pro's
// UI wording, which calls Specific "Selected object(s)" and would have led
// straight to an invalid enum in the model.
type SynchronizationType string

const (
	// SynchronizationTypeAll synchronizes the whole offline database. This is
	// the platform default when the property is absent.
	SynchronizationTypeAll SynchronizationType = "All"
	// SynchronizationTypeUnsynchronized sends only objects with uncommitted
	// offline changes. Introduced in Mendix 9.4.0.
	SynchronizationTypeUnsynchronized SynchronizationType = "Unsynchronized"
	// SynchronizationTypeSpecific synchronizes the objects and lists named in
	// VariableNames.
	SynchronizationTypeSpecific SynchronizationType = "Specific"
)

// SynchronizeAction synchronizes the offline database with the server. It is
// nanoflow-only — Mendix rejects it in a microflow, which runs server-side.
type SynchronizeAction struct {
	model.BaseElement
	ErrorHandlingType ErrorHandlingType   `json:"errorHandlingType,omitempty"`
	SyncType          SynchronizationType `json:"syncType,omitempty"`
	// VariableNames holds the object/list variables for SynchronizationTypeSpecific,
	// stored as a BSON array of bare names (no `$`). Empty for the other modes.
	VariableNames []string `json:"variableNames,omitempty"`
}

func (SynchronizeAction) isMicroflowAction() {}

// UnsupportedAction is a read-only stand-in for a microflow action the reader
// has no mapping for. It carries the stored `$Type` so DESCRIBE can name what it
// could not render, instead of the anonymous "-- Empty action" that made a
// missing mapping indistinguishable from an activity with no action at all
// (upstream #863).
//
// It is deliberately inert on the write side: `microflowActionToGen` has no case
// for it, so an UnsupportedAction never reaches BSON. That is the safe default —
// the reader kept only the type name and the error-handling type, so writing it
// back would produce an activity stripped of everything else.
type UnsupportedAction struct {
	model.BaseElement
	// StorageType is the BSON `$Type`, e.g. "Microflows$SynchronizeAction".
	StorageType       string            `json:"storageType,omitempty"`
	ErrorHandlingType ErrorHandlingType `json:"errorHandlingType,omitempty"`
}

func (UnsupportedAction) isMicroflowAction() {}

// RangeSingleObjectOf returns the ConstantRange.SingleObject value to store:
// the explicit range flag when set, otherwise the result-variable flag, which is
// what every caller relied on before the two axes were separated. (issue #881)
func RangeSingleObjectOf(h *ResultHandlingMapping) bool {
	if h == nil {
		return false
	}
	if h.RangeSingleObject != nil {
		return *h.RangeSingleObject
	}
	return h.SingleObject
}
