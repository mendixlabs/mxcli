# Available Tables

The catalog provides several tables that can be queried using standard SQL syntax. Use `LIST CATALOG TABLES` to list all available tables in your catalog.

## Discovering Tables

```sql
LIST CATALOG TABLES;
```

## Core Tables

### CATALOG.ENTITIES

Information about all entities in the project.

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Entity name |
| `ModuleName` | Module containing the entity |
| `QualifiedName` | Full qualified name (Module.Entity) |
| `EntityType` | Persistent, Non-Persistent, View, External |
| `Description` | Documentation text |
| `AttributeCount` | Number of attributes |
| `AccessRuleCount` | Number of access rules defined |

```sql
SELECT Name, EntityType, AttributeCount
FROM CATALOG.ENTITIES
WHERE ModuleName = 'Sales'
ORDER BY Name;
```

### CATALOG.ATTRIBUTES

Information about entity attributes.

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Attribute name |
| `EntityId` | Parent entity ID |
| `AttributeType` | String, Integer, Decimal, Boolean, DateTime, etc. |

```sql
SELECT a.Name, a.AttributeType
FROM CATALOG.ATTRIBUTES a
JOIN CATALOG.ENTITIES e ON a.EntityId = e.Id
WHERE e.QualifiedName = 'Sales.Customer';
```

### CATALOG.MODULES

One row per module, including System and Marketplace modules.

| Column | Description |
|--------|-------------|
| `Id` | Module UUID |
| `Name` | Module name |
| `Source` | `""` for your own modules and System; `"Marketplace v1.2.3"` for a downloaded module |
| `AppStoreVersion` | Marketplace version, when downloaded |
| `Description` | Always empty: a Mendix module has no documentation property |
| `DomainModelDocumentation` | The module's domain model's documentation — the module-level text an author can write |

```sql
SELECT Name FROM CATALOG.MODULES
WHERE Source = '' AND COALESCE(DomainModelDocumentation, '') = '';
```

### CATALOG.FOLDERS

One row per folder, in every module, empty folders included. A document's
`Folder` column names only the folders that hold a document, so an empty folder
appears nowhere else.

| Column | Description |
|--------|-------------|
| `Id` | Folder UUID |
| `Name` | Folder name |
| `ModuleName` | Module the folder is in |
| `Path` | `Objects/Order` — spelled as a document's `Folder` column, so the two join. A folder name that itself holds `/` is not escaped (`LIST FOLDERS` prints it as `\/`) |
| `ParentPath` | Path of the enclosing folder; `''` directly in the module |
| `Depth` | `1` directly in the module |
| `DocumentCount` | Documents directly in the folder, not in its subfolders |
| `FolderCount` | Folders directly in the folder |

```sql
-- Empty folders in your own modules
SELECT f.ModuleName, f.Path FROM CATALOG.FOLDERS f
JOIN CATALOG.MODULES m ON m.Name = f.ModuleName
WHERE m.Source = '' AND f.DocumentCount = 0 AND f.FolderCount = 0;
```

### CATALOG.ANNOTATIONS

One row per **domain model** annotation, in every module. A microflow's
annotations are rows of `CATALOG.ACTIVITIES` (`ActivityType = 'Annotation'`).

| Column | Description |
|--------|-------------|
| `Id` | Annotation UUID |
| `DomainModelId` | The domain model holding it |
| `ModuleName` | Module of that domain model |
| `Caption` | The full text, newlines kept |
| `X`, `Y`, `Width` | Place and width on the domain model canvas |

```sql
SELECT ModuleName, Caption FROM CATALOG.ANNOTATIONS WHERE Caption LIKE '%TODO%';
```

### CATALOG.ASSOCIATIONS

Information about entity associations, same-module and cross-module.

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Association name |
| `QualifiedName` | `Module.Association` |
| `ModuleName` | Module that owns the association |
| `FromEntity` | FROM entity qualified name (the one that owns the reference) |
| `ToEntity` | TO entity qualified name; for a cross-module association, the other module's entity |
| `AssociationType` | `Reference` or `ReferenceSet` |
| `Owner` | `Default` or `Both` |
| `StorageFormat` | `Column` or `Table` |
| `Description` | Documentation |
| `ToDeleteBehavior` | Delete behaviour of the TO end — Mendix's `ChildDeleteBehavior`, the end MDL's `on delete` clause sets: `DeleteMeButKeepReferences` (default), `DeleteMeAndReferences`, `DeleteMeIfNoReferences` |
| `FromDeleteBehavior` | Delete behaviour of the FROM end — Mendix's `ParentDeleteBehavior` (Studio Pro only) |
| `ToDeleteErrorMessage` / `FromDeleteErrorMessage` | Message shown when a `DeleteMeIfNoReferences` delete on that end is refused |

Mendix's `Parent`/`Child` pointer names are inverted relative to MDL's FROM/TO:
`ParentPointer` is the FROM entity and `ChildPointer` the TO entity, so the
`Child*` delete behaviour belongs to the TO end. Mendix always stores both ends,
so an explicitly set behaviour is one that is not the default. System module
associations have no stored delete behaviour and read as `''`.

```sql
SELECT QualifiedName, ToDeleteBehavior, FromDeleteBehavior
FROM CATALOG.ASSOCIATIONS
WHERE ToDeleteBehavior <> 'DeleteMeButKeepReferences'
   OR FromDeleteBehavior <> 'DeleteMeButKeepReferences';
```

### CATALOG.MICROFLOWS

Information about microflows, nanoflows, rules and testflows
(`CATALOG.NANOFLOWS`, `CATALOG.RULES` and `CATALOG.TESTFLOWS` are the subsets).

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Microflow name |
| `ModuleName` | Module containing the microflow |
| `QualifiedName` | Full qualified name |
| `Folder` | Folder path within the module |
| `MicroflowType` | `MICROFLOW`, `NANOFLOW`, `RULE` or `TESTFLOW` (Mendix 11.18) |
| `ReturnType` | Return type of the microflow |
| `ReturnVariableName` | The name the return value is given in a caller (`as $Result`), without `$`; empty when none is set |
| `Description` | Documentation text |
| `ParameterCount` | Number of parameters |
| `ActivityCount` | Activities at the top level of the flow, excluding start/end events and merges. A loop counts as one |
| `TotalActivityCount` | `ActivityCount` plus every activity inside a loop, at any depth |
| `Complexity` | McCabe cyclomatic complexity |
| `MarkAsUsed` | 1 when Studio Pro's "Mark as used" is set: an entry point with no inbound reference |
| `URL` | The microflow's URL (deep link), if any; empty for nanoflows and rules |
| `AssertCount` | A testflow's Assert activities, loop bodies included; 0 for every other flow |

```sql
SELECT Name, ReturnType, ActivityCount, TotalActivityCount
FROM CATALOG.MICROFLOWS
WHERE ModuleName = 'Sales'
ORDER BY Name;
```

A testflow's calls are in `CATALOG.REFS` with `SourceType = 'TESTFLOW'`, so the
microflows a module's tests reach are:

```sql
SELECT DISTINCT TargetName
FROM CATALOG.REFS
WHERE SourceType = 'TESTFLOW' AND RefKind = 'call';
```

### CATALOG.ACTIVITIES

One row per object in a microflow, nanoflow, rule or testflow body — activities, splits,
merges, events, loops and annotations. Populated by `REFRESH CATALOG FULL`.

**Loop bodies are included.** The objects inside a loop, at any depth, are rows
too, with `ParentLoopId` naming the loop. Earlier releases left them out; a
query written then that should keep its old result filters on
`ParentLoopId = ''`.

| Column | Description |
|--------|-------------|
| `Id` | The object's ID |
| `MicroflowId`, `MicroflowQualifiedName`, `ModuleName` | The flow it belongs to |
| `Sequence` | Pre-order position in the flow: a loop, then its body, then the loop's next sibling |
| `ParentLoopId` | `Id` of the enclosing loop; empty at the top level |
| `LoopDepth` | Number of enclosing loops; 0 at the top level |
| `ActivityType` | `ActionActivity`, `ExclusiveSplit`, `InheritanceSplit`, `ExclusiveMerge`, `LoopedActivity`, `Annotation`, `StartEvent`, `EndEvent`, … |
| `ActionType` | The action of an `ActionActivity`, e.g. `RetrieveAction`, `JavaActionCallAction`, `WebServiceCallAction` |
| `Name` | `ActionType` for an action activity, otherwise `ActivityType` |
| `Caption` | The stored caption: an activity's, a split's, or an annotation's text. Empty for events, merges and loops. With `AutoGenerateCaption` it holds Studio Pro's stored placeholder (often `Activity`) |
| `AutoGenerateCaption` | 1 when Studio Pro generates the activity's caption |
| `Description` | Documentation of an action activity, split or loop |
| `EntityRef` | Entity of a create object, a database retrieve, or a change, commit or delete (the variable's entity, when the flow types it) |
| `ServiceRef`, `ActionRef` | Called service and operation: REST, web service, OData action. For a microflow, nanoflow, Java or JavaScript action call, `ActionRef` is the called document and `ServiceRef` is empty. For an import or export action it is the mapping, and for a REST call that uses mappings the response (import) mapping, else the request one; every mapping is a `mapping_call` row in `refs` |
| `QueueRef` | Task queue a microflow or Java action call runs in; empty when it runs in place |
| `OutputVariable` | The variable the object defines, without `$`: an action's output, a declared variable, a loop's iterator. Empty for a call whose result is not used |
| `UsesReturnValue` | 1 when a call puts its result in a variable. Studio Pro stores "Use return value" on calls to flows that return nothing; those read 0 here |
| `InputVariable` | The variable a change, commit, delete or rollback, change list or change variable works on, or a loop's list; without `$` |
| `BackgroundColor` | An action activity's background colour (`Default`, `Red`, `Orange`, …) |
| `ReturnValue` | An end event's return value expression, e.g. `$Total` |
| `UseRequestTimeout`, `TimeoutExpression` | "Use a timeout" and its seconds, for a REST or web service call |
| `ConditionExpression` | An exclusive split's expression |
| `ConditionRule` | The rule a rule-based split calls |
| `ErrorHandlingType` | `Rollback`, `Custom`, `CustomWithoutRollBack` (capital B), `Continue` or `Abort` — read from the action for an action activity |
| `LogLevel`, `LogNodeExpression`, `LogMessage` | A log message action's level, node expression (`'MyNode'` or `getKey(…)`) and template |
| `CommitType` | Create/change object, import mapping, REST call with an import mapping: `Yes`, `YesWithoutEvents` or `No` |
| `WithEvents` | 1 for a commit with events, and any other action with `CommitType` `Yes` |
| `RetrieveSource` | `database` or `association` |
| `X`, `Y` | The object's stored middle point on the canvas, as `describe` prints it in `@position`. Y grows downwards. Inside a loop it is relative to the loop's box, not to the canvas |
| `Width`, `Height` | The object's box size |

```sql
-- Database retrieves inside a loop (N+1 queries)
SELECT MicroflowQualifiedName, EntityRef, LoopDepth
FROM CATALOG.ACTIVITIES
WHERE ActionType = 'RetrieveAction' AND RetrieveSource = 'database' AND ParentLoopId <> '';

-- Microflows called from inside a loop, synchronously (a queued call runs outside it)
SELECT MicroflowQualifiedName, ActionRef
FROM CATALOG.ACTIVITIES
WHERE ActionType = 'MicroflowCallAction' AND ParentLoopId <> '' AND QueueRef = '';
```

### CATALOG.FLOW_EXPRESSIONS

One row per expression, XPath constraint or variable reference stored on an
object of a microflow, nanoflow or rule, loop bodies included, with the `$`
variables it reads. Full build only. Captions and documentation are not rows,
and neither is a name an action defines (that is `ACTIVITIES.OutputVariable`).

| Column | Description |
|--------|-------------|
| `Id` | `<flow id>#<ordinal>` |
| `ActivityId` | The `CATALOG.ACTIVITIES` row the value is stored on |
| `MicroflowId`, `MicroflowQualifiedName`, `ModuleName` | The flow |
| `Ordinal` | Position in the flow, in the order of `ACTIVITIES.Sequence` |
| `OwnerType`, `Property` | The stored `$Type` and property holding the value, e.g. `Microflows$EndEvent`/`ReturnValue`, `Microflows$DatabaseRetrieveSource`/`XpathConstraint`, `Microflows$CommitAction`/`CommitVariableName` |
| `Kind` | `expression`, `xpath`, or `variable` for a property naming the variable the object works on |
| `Text` | The expression or constraint; for `variable`, the name without `$` |
| `Variables` | JSON array of the variables read, without `$`, sorted. Variables inside string literals are not counted |

```sql
-- Everything that reads $Order in one microflow
SELECT ActivityId, OwnerType, Property, Text
FROM CATALOG.FLOW_EXPRESSIONS
WHERE MicroflowQualifiedName = 'Services.SaveOrder' AND Variables LIKE '%"Order"%';
```

The built-in rule QUAL007 (off by default) uses this table to report variables
and parameters a flow never reads, as Studio Pro's CW0094 does.

### CATALOG.FLOWS

One row per sequence flow and annotation flow of a microflow, nanoflow or rule,
loop bodies included. Populated by `REFRESH CATALOG FULL`. Both ends are
`CATALOG.ACTIVITIES.Id` values.

| Column | Description |
|--------|-------------|
| `Id` | The flow's ID |
| `FlowType` | `SequenceFlow` or `AnnotationFlow` |
| `MicroflowId`, `MicroflowQualifiedName`, `ModuleName` | The flow document it belongs to |
| `Sequence` | Stored order: each collection's sequence flows, then its annotation flows |
| `OriginId`, `DestinationId` | The activity the line leaves and enters. An annotation flow runs from the annotation to the object it is attached to |
| `IsErrorHandler` | 1 for the flow into an activity's custom error handler (`on error … begin … end error` in `describe`) |
| `CaseValue` | The branch a split's flow takes: `true` / `false`, an enumeration value or `(empty)`, or an inheritance split's entity. Empty for an unconditional flow |
| `OriginConnectionIndex`, `DestinationConnectionIndex` | The side the line leaves and enters: 0 top, 1 right, 2 bottom, 3 left |

```sql
-- Custom error handlers whose first activity logs below level Error
SELECT f.MicroflowQualifiedName, a.LogLevel
FROM CATALOG.FLOWS f
JOIN CATALOG.ACTIVITIES a ON a.Id = f.DestinationId
WHERE f.IsErrorHandler = 1 AND a.ActionType = 'LogMessageAction' AND a.LogLevel <> 'Error';

-- The activity each annotation is attached to
SELECT f.MicroflowQualifiedName, n.Caption, a.ActionType
FROM CATALOG.FLOWS f
JOIN CATALOG.ACTIVITIES n ON n.Id = f.OriginId
JOIN CATALOG.ACTIVITIES a ON a.Id = f.DestinationId
WHERE f.FlowType = 'AnnotationFlow';
```

### CATALOG.WORKFLOW_ACTIVITIES

One row per activity of a workflow, in walk order: the main flow, each
activity followed by the paths of its boundary events, then the event
sub-processes. Populated by every catalog build. A slot that names nothing is
NULL.

| Column | Description |
|--------|-------------|
| `Id` | The activity's ID |
| `WorkflowId`, `WorkflowQualifiedName`, `ModuleName` | The workflow it belongs to (`CATALOG.WORKFLOWS.Id`) |
| `Sequence` | Walk order within the workflow |
| `Name`, `Caption` | As in Studio Pro |
| `ActivityType` | `UserTask`, `MultiUserTask`, `SystemTask`, `CallMicroflow`, `AIAgentTask`, `CallWorkflow`, `Decision`, `ParallelSplit`, `JumpTo`, `WaitForTimer`, `WaitForNotification`, `StartWorkflow`, `EndWorkflow`, and the event sub-process and path-end kinds |
| `Microflow` | The microflow a system task, call-microflow activity or AI agent task runs |
| `UserSourceMicroflow` | A user task's targeting microflow (users or groups) |
| `OnCreatedMicroflow` | A user task's on-created microflow |
| `CompletionMicroflow` | A multi-user task's completion microflow |
| `Page`, `UserTaskEntity` | A user task's page and task entity |
| `CalledWorkflow` | The workflow a call-workflow activity calls |
| `Annotation` | The activity's note (`@annotation` in `describe`); for a standalone note (`WorkflowAnnotation`) its text. Empty for none |

`CATALOG.WORKFLOWS.Annotation` is the workflow's header note, the `annotation '…'` that
`describe workflow` prints. Studio Pro stores it on the start activity, so it is
usually also that `StartWorkflow` row's `Annotation`.

`CATALOG.REFS` records that a workflow calls a microflow; this table says from
which kind of activity and which slot.

```sql
-- Microflows that system tasks run, without the WF_SYS_ prefix
SELECT WorkflowQualifiedName, Name, Microflow
FROM CATALOG.WORKFLOW_ACTIVITIES
WHERE ActivityType = 'SystemTask' AND Microflow NOT LIKE '%.WF_SYS_%';
```

### CATALOG.PAGES

Information about pages and their properties.

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Page name |
| `QualifiedName` | Full qualified name |
| `ModuleName` | Module containing the page |
| `Folder` | Folder path within the module |
| `Title` | Page title in the project's default language (else en_US, else the lowest-sorted non-empty language). Every translation is in `CATALOG.STRINGS` (`StringContext = 'Forms$Page.Title'`) |
| `URL` | Page URL if configured |
| `LayoutRef` | Qualified name of the layout (full build only) |
| `Description` | Documentation text |
| `ParameterCount` | Number of page parameters |
| `WidgetCount` | Number of widgets (full build only; 0 otherwise) |
| `Excluded` | 1 when the page is excluded from the project |
| `MarkAsUsed` | 1 when Studio Pro's "Mark as used" is set |
| `Class`, `Style`, `DynamicClasses` | The page's own Appearance: CSS class, inline style and dynamic-classes expression (full build only) |

```sql
SELECT Name, Title, URL
FROM CATALOG.PAGES
WHERE ModuleName = 'Sales'
ORDER BY Name;
```

Page **templates** are not pages and are not in this table — see
`CATALOG.PAGE_TEMPLATES`.

### CATALOG.SNIPPETS

Snippets (`Forms$Snippet`).

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Snippet name |
| `QualifiedName` | Full qualified name |
| `ModuleName` | Module containing the snippet |
| `Folder` | Folder path within the module |
| `Description` | Documentation text |
| `ParameterCount` | Number of snippet parameters |
| `WidgetCount` | Number of widgets (full build only; 0 otherwise) |
| `Excluded` | 1 when the snippet is excluded from the project |

```sql
-- UI documents excluded from the project, for cleanup
SELECT 'PAGE' AS Kind, QualifiedName FROM CATALOG.PAGES WHERE Excluded
UNION ALL SELECT 'SNIPPET', QualifiedName FROM CATALOG.SNIPPETS WHERE Excluded
UNION ALL SELECT 'LAYOUT', QualifiedName FROM CATALOG.LAYOUTS WHERE Excluded;
```

### CATALOG.WIDGETS

One row per widget **instance** on a page or snippet. Full build only
(`refresh catalog full`); a fast build leaves the table empty.

| Column | Description |
|--------|-------------|
| `Id` | The widget's element ID |
| `Name` | Widget name |
| `WidgetType` | Storage type (`Forms$DataView`, `Forms$ActionButton`, …); a pluggable widget's id (`com.mendix.widget.web.datagrid.Datagrid`) |
| `ContainerId`, `ContainerQualifiedName`, `ContainerType` | The page, snippet or layout holding the widget; `ContainerType` is `PAGE`, `SNIPPET` or `LAYOUT`. `UPDATE WIDGETS` changes page and snippet widgets only |
| `ModuleName`, `Folder` | The container's module and folder |
| `EntityRef`, `AttributeRef`, `MicroflowRef`, `NanoflowRef`, `PageRef`, `SnippetRef` | What the widget's own content references: datasource entity, bound attribute, action or datasource flow, the page its action opens, the snippet a snippet call places |
| `ParentWidgetId` | `Id` of the nearest widget **in this table** that encloses it; empty at the page or snippet root. What the catalog skips is transparent: the synthetic `conditionalVisibilityWidget…` container, layout grid rows and columns, tab pages, a pluggable widget's properties and object-list items. A widget in a layout grid column or a data grid 2 column has the grid as its parent |
| `Depth` | Number of ancestors in this table: 0 at the root. A list view **template** is a row of its own, so its widgets are two below the list view. A snippet call is not entered: a snippet's widgets have their own rows, depth 0 at the snippet root |
| `Class`, `Style`, `DynamicClasses` | The widget's Appearance |
| `ActionType` | Stored type of the primary action — `Action` (buttons), else `OnClickAction` (containers), else `ClickAction` (list views, images): `Forms$DeleteClientAction`, `Forms$MicroflowAction`, `Forms$CallNanoflowClientAction`, `Forms$FormAction` (show page), `Forms$NoAction`, …; empty for a widget without one. A pluggable widget's actions are not read |
| `HasConfirmation` | 1 when the primary action asks for confirmation. Only microflow, nanoflow and workflow calls have that setting; a delete action never does |
| `Caption` | The widget's own caption in the project's default language (buttons and labels; an input's label and a dynamic text's content are not its caption); `''` when it has none |
| `Tooltip` | The widget's tooltip in the project's default language; `''` when none is set |
| `Properties` | A pluggable widget's settings as a JSON object keyed by the widget's own property keys, e.g. `{"itemSelection":"Multi","pagination":"virtualScrolling",…}`. Values are strings as stored (enumeration key, `true`/`false`, number, expression, qualified attribute, text in the default language, selection, an action's stored type); unset ones are left out. `{}` for a built-in widget, so `json_extract` works over every row |
| `ObjectId`, `Slot` | For a widget placed in a pluggable widget's property: the `CATALOG.WIDGET_OBJECTS` item it sits in (a data grid 2 column; empty directly on the widget) and the property's key (`content`, `filter`, `emptyPlaceholder`) |

```sql
-- Widgets nested more than five deep, deepest first
SELECT ContainerQualifiedName, Name, WidgetType, Depth
FROM CATALOG.WIDGETS
WHERE Depth > 5
ORDER BY Depth DESC;

-- Buttons that delete without going through a flow
SELECT ContainerQualifiedName, Name
FROM CATALOG.WIDGETS
WHERE ActionType = 'Forms$DeleteClientAction';

-- Data grid 2s whose selection is not Multi
SELECT ContainerQualifiedName, Name, json_extract(Properties, '$.itemSelection') AS Selection
FROM CATALOG.WIDGETS
WHERE WidgetType = 'com.mendix.widget.web.datagrid.Datagrid'
  AND json_extract(Properties, '$.itemSelection') <> 'Multi';
```

### CATALOG.WIDGET_OBJECTS

One row per item of a pluggable widget's object-list property: a data grid 2's
columns, a chart's series. Full build only.

| Column | Description |
|--------|-------------|
| `Id` | The item's element ID; a widget placed in it has this as `ObjectId` |
| `WidgetId` | The `CATALOG.WIDGETS` row the item belongs to |
| `ParentObjectId` | The enclosing item, for an object list inside another item; empty otherwise |
| `ListKey`, `Ordinal` | The object-list property's key (`columns`) and the 0-based position in it |
| `Properties` | The item's settings as JSON, as `CATALOG.WIDGETS.Properties`: a column's `showContentAs`, `attribute`, `hidable`, `visible`, `header`, … |
| `ContainerId`, `ContainerQualifiedName`, `ContainerType`, `ModuleName` | As in `CATALOG.WIDGETS` |

```sql
-- Data grid 2 columns without a filter widget
SELECT o.ContainerQualifiedName, w.Name AS Grid, o.Ordinal + 1 AS ColumnNo,
       json_extract(o.Properties, '$.attribute') AS Attribute
FROM CATALOG.WIDGET_OBJECTS o
JOIN CATALOG.WIDGETS w ON o.WidgetId = w.Id
LEFT JOIN CATALOG.WIDGETS f ON f.ObjectId = o.Id AND f.Slot = 'filter'
WHERE o.ListKey = 'columns'
  AND w.WidgetType = 'com.mendix.widget.web.datagrid.Datagrid'
  AND f.Id IS NULL;
```

### CATALOG.WIDGET_ACTIONS

One row per microflow or nanoflow a widget calls, with the event or property
that calls it. `CATALOG.WIDGETS.MicroflowRef` holds one microflow per widget and
`CATALOG.REFS` one edge per page, so this is the table that says *when* a flow
runs. Full build only.

| Column | Description |
|--------|-------------|
| `Id` | The widget's ID and the row's position, `<WidgetId>#<n>` |
| `WidgetId` | The `CATALOG.WIDGETS` row that calls the flow |
| `Event` | For a built-in widget the stored property without `Action`: `OnChange`, `OnEnter`, `OnLeave`, `OnEnterKeyPress`, `DataSource`, and `OnClick` for every click (a button's action, a list view's click action). For a pluggable widget the property key its package declares: `onClick`, `datasource`, … |
| `TargetType`, `Target` | `MICROFLOW` or `NANOFLOW`, and its qualified name |
| `ContainerId`, `ContainerQualifiedName`, `ContainerType`, `ModuleName` | As in `CATALOG.WIDGETS` |

```sql
-- On-change microflows that do not follow the OCh_ prefix
SELECT a.ContainerQualifiedName, w.Name AS Widget, a.Target
FROM CATALOG.WIDGET_ACTIONS a
JOIN CATALOG.WIDGETS w ON a.WidgetId = w.Id
WHERE a.Event = 'OnChange' AND a.TargetType = 'MICROFLOW'
  AND instr(a.Target, '.OCh_') = 0;
```

### CATALOG.PAGE_TEMPLATES

The starting points Studio Pro's "new page" dialog offers (`Forms$PageTemplate`).
A separate document type from pages: Atlas_Web_Content ships 46 templates and no
pages at all.

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Template name |
| `ModuleName` | Module containing the template |
| `QualifiedName` | Full qualified name |
| `Folder` | Folder path within the module |
| `Description` | Documentation |

There is no `DESCRIBE PAGE TEMPLATE`, so a template is indexed but not
describable — tools that walk a module report it as *unknown*, never as
unchanged.

### CATALOG.LAYOUTS

Page layouts (`Forms$Layout`), including those in Marketplace modules such as
Atlas_Core.

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `Name` | Layout name |
| `QualifiedName` | Full qualified name |
| `ModuleName` | Module containing the layout |
| `Folder` | Folder path within the module |
| `LayoutType` | `Responsive`, `Phone`, `Tablet`, `ModalPopup` (web); `Default`, `Popup` (native) |
| `Platform` | `Web` or `Native` — the platform every page on this layout renders on. React-client errors such as CE0582 apply to `Web` pages only |
| `Description` | Documentation text |
| `Excluded` | 1 when the layout is excluded from the project |
| `Class`, `Style`, `DynamicClasses` | The layout's own Appearance (full build only). Its widgets are in `CATALOG.WIDGETS` with `ContainerType = 'LAYOUT'` |

```sql
-- pages on a native layout (needs a full build for LayoutRef)
SELECT p.QualifiedName
FROM CATALOG.PAGES p JOIN CATALOG.LAYOUTS l ON l.QualifiedName = p.LayoutRef
WHERE l.Platform = 'Native';
```

### CATALOG.ACCESS_RULES

Information about entity access rules (available after full refresh).

| Column | Description |
|--------|-------------|
| `Id` | Unique identifier |
| `EntityId` | Entity this rule applies to |
| `UserRole` | Role this rule grants access to |
| `AllowRead` | Whether read access is granted |
| `AllowWrite` | Whether write access is granted |

```sql
SELECT e.QualifiedName, ar.UserRole, ar.AllowRead, ar.AllowWrite
FROM CATALOG.ACCESS_RULES ar
JOIN CATALOG.ENTITIES e ON ar.EntityId = e.Id
WHERE e.ModuleName = 'Sales';
```

### CATALOG.SCHEDULED_EVENTS

Scheduled events — Mendix's cron.

| Column | Description |
|--------|-------------|
| `Name`, `QualifiedName`, `ModuleName`, `Folder` | Identity |
| `Microflow` | Qualified name of the microflow the event runs |
| `Repeat` | Schedule variant: `Minute`, `Hour`, `Day`, `Week`, `MonthDate`, `MonthWeekday`, `YearDate`, `YearWeekday` |
| `RepeatDescription` | The schedule as a phrase, e.g. `weekly Mon/Fri at 09:30` |
| `IntervalSeconds` | Gap between runs, derived from the schedule |
| `Enabled` | 1 if the event runs |
| `TimeZone` | `UTC` or `Server` |
| `OnOverlap` | `DelayNext` or `SkipNext` |

`IntervalSeconds` comes from the schedule, **not** from the stored
`Interval`/`IntervalType` pair. Those are a legacy sibling that Studio Pro writes
and does not keep in sync — a shipped Mendix module stores `0`/`Minute` beside a
daily schedule — so a query keyed on them would read a nightly job as firing
every 0 seconds. Month and year figures are averages (30 and 365 days): the
column is for thresholds and ordering, not calendar arithmetic.

```sql
-- Anything that fires more often than once a minute
select QualifiedName, RepeatDescription, Microflow
from CATALOG.SCHEDULED_EVENTS
where Enabled = 1 and IntervalSeconds < 60;

-- Scheduled events whose microflow no longer exists
select se.QualifiedName, se.Microflow
from CATALOG.SCHEDULED_EVENTS se
left join CATALOG.MICROFLOWS m on m.QualifiedName = se.Microflow
where m.Id is null;
```

A scheduled event also produces a `schedule` row in `CATALOG.REFS`, so
`list callers of <microflow>` and the dead-asset analysis both see it. Without
that edge a microflow run only by a scheduled event looked unreferenced.

### CATALOG.TASK_QUEUES

Task queues. (`CATALOG.QUEUES` is the old name, still accepted.)

| Column | Description |
|--------|-------------|
| `Name`, `QualifiedName`, `ModuleName`, `Folder` | Identity |
| `Parallelism` | How many tasks run at once — an **expression string**, not a number |
| `ClusterWide` | 1 if the limit applies across the cluster |

`Parallelism` is stored as text because Mendix stores an expression: a query must
not assume it parses as an integer.

```sql
select QualifiedName, Parallelism, ClusterWide from CATALOG.TASK_QUEUES;
```

### Offline synchronization

`CATALOG.OFFLINE_ENTITY_CONFIGS` — one row per entity an offline navigation
profile synchronizes.

```sql
select ProfileName, EntityQualifiedName, SyncMode, XPathConstraint
  from CATALOG.OFFLINE_ENTITY_CONFIGS
 where SyncMode = 'All';
```

`CATALOG.NAVIGATION_PROFILES.OfflineEntityCount` says how many and nothing
else; this table is what makes "which entities does this profile sync, and
how?" answerable — the first question anyone auditing an offline app asks.

`SyncMode` is the value Mendix stores, not the caption Studio Pro shows: `All`,
`Constrained`, `Never`, `None`, `NoneAndPreserveData`, `Online`. Its dialog's
"All Objects" is `All` and "By XPath" is `Constrained`.

`CompatibilityMode` is indexed although MDL cannot author it. The catalog
reports what is stored, and a flag invisible to every query is one nobody
discovers until it matters.

A configured entity also produces a `sync` row in `CATALOG.REFS`, so
`list references to Sales.Order` names the profiles that download it:

```sql
select SourceName, TargetName from CATALOG.REFS where RefKind = 'sync';
```

**Every mode gets an edge, including the ones that download nothing.** A
profile with `sync Sales.Audit never` still *names* that entity, so renaming or
dropping it leaves the configuration dangling — which is precisely what a
reference edge exists to reveal.

### Entity event handlers

`CATALOG.ENTITY_EVENT_HANDLERS` — one row per entity event handler: which
moment, which event, and which microflow runs.

```sql
select EntityQualifiedName, Moment, Event, Microflow
  from CATALOG.ENTITY_EVENT_HANDLERS
 where Moment = 'Before' and Event = 'Commit';
```

`CATALOG.ENTITIES.HasEventHandlers` says some exist and nothing else — the same
shape `NavigationProfile.OfflineEntityCount` had. The distinction the flag loses
is the one that matters: a `Before` handler with `RaiseErrorOnFalse` can **veto**
the commit, an `After` handler cannot.

`Moment` is `Before` or `After`. `Event` is the value Mendix stores, not the
caption Studio Pro shows: `Create`, `Commit`, `Delete`, `RollBack` — note the
**capital B**, which `generated/metamodel` confirms
(`DomainModelsEventRollBack = "RollBack"`) and which disagrees with every
neighbouring enum in that file, where the same word is `Rollback`. A query
spelling it the expected way returns zero rows rather than an error.

A handler also produces an `event` row in `CATALOG.REFS`, so a microflow that
runs only as a handler has callers:

```sql
select SourceName, TargetName from CATALOG.REFS where RefKind = 'event';
```

Without that edge the handler microflow was reported dead from three directions
at once — `list callers` said `(no callers found)`, `CATALOG.GRAPH_DEAD_ASSETS`
listed it, and `mxcli lint` emitted **QUAL004** "is not called from anywhere"
with the suggestion *Remove if unused* — on code that runs on every commit
([mendixlabs/mxcli#1127](https://github.com/mendixlabs/mxcli/issues/1127)).

The edge carries neither the moment nor the event; `refs` has no column for
them, and a kind per combination would put eight kinds into every consumer's
list to say one thing. Which moment and which event is this table's question.

## Agent Tables

The Agent Editor's documents, with the settings their JSON contents hold
([ako/mxcli#2075](https://github.com/ako/mxcli/issues/2075)). A boolean that a
document does not store, as an older Agent Editor does not, is `NULL` rather
than `0`, so a query can tell "off" from "never set".

**Absent is `NULL`.** Every reference column (`Model`, `Entity`, `Document`,
`KnowledgeBase`, `KeyConstant`, `Endpoint`, `AuthenticationMicroflow`) and
every optional number or switch is `NULL` when there is none, so "no endpoint"
and "no selected model" are both `IS NULL`. A plain text setting (`ToolChoice`,
`ToolType`, `UserAccessApproval`) is the stored text, `''` when the document
stores none ([ako/mxcli#2093](https://github.com/ako/mxcli/issues/2093)).

### CATALOG.AGENTS

| Column | Description |
|--------|-------------|
| `UsageType` | `Chat` or `Task` |
| `Model` | The AI model document, qualified name (`NULL` if none) |
| `SelectedModel`, `SelectedModelName` | The model picked from the provider's list, by id and display name (`NULL` if none) |
| `ToolChoice`, `MaxTokens`, `Temperature`, `TopP` | Generation settings: `MaxTokens`, `Temperature` and `TopP` are `NULL` when not set, `ToolChoice` is `''` |
| `EnableBackendStreaming`, `EnableUIStreaming` | `1`, `0`, or `NULL` when the document does not store the switch |
| `Entity` | The context entity, qualified name (`NULL` if none) |
| `Variables` | The prompt variable keys, comma-separated |
| `ToolCount`, `KnowledgeBaseCount`, `MCPServiceCount` | Entries in the agent's tool lists. `ToolCount` excludes MCP services |

### CATALOG.AGENT_TOOLS

One row per entry of an agent's tools list that `ToolCount` counts: a
microflow, nanoflow or agent it calls. Its consumed MCP services are in
`CATALOG.AGENT_MCP_SERVICES`, as `MCPServiceCount` counts them.

| Column | Description |
|--------|-------------|
| `AgentId`, `Agent` | The agent's id and qualified name |
| `Name`, `Description` | What the model sees |
| `ToolType` | `Microflow`, or empty |
| `Document` | The microflow, nanoflow or agent, qualified name |
| `Enabled` | `1` or `0` |
| `UserAccessApproval` | `HiddenForUser`, `VisibleForUser`, `UserConfirmationRequired`, or empty when not stored |
| `DisplayTitle`, `DisplayDescription` | What the user sees of the call, `NULL` when not stored |

`CATALOG.AGENT_MCP_SERVICES` has the same columns for the agent's MCP services,
with `Document` named `Service` and no `ToolType`.

```sql
-- Tools an agent can run without the user's approval
SELECT Agent, Name, Document FROM CATALOG.AGENT_TOOLS
WHERE Enabled = 1 AND UserAccessApproval <> 'UserConfirmationRequired';
```

### CATALOG.AGENT_KNOWLEDGE_BASES

One row per entry of an agent's knowledge base tools list: `Agent`, `Name`,
`Description`, `KnowledgeBase` (qualified name), `Collection`, `MaxResults`,
`MinSimilarity`, `IsVisible` and `Enabled`.

### Models, knowledge bases and MCP services

| Table | Columns beyond the document's |
|-------|-------------------------------|
| `CATALOG.AI_MODELS` | `Provider`, `ModelType`, `DisplayName`, `KeyConstant` |
| `CATALOG.KNOWLEDGE_BASES` | `Provider`, `KeyConstant` |
| `CATALOG.CONSUMED_MCP_SERVICES` | `ProtocolVersion`, `Version`, `ConnectionTimeoutSeconds`, `Endpoint` (the String constant holding the server URL, `NULL` when none: the service connects nowhere), `AuthenticationMicroflow` |
| `CATALOG.PUBLISHED_MCP_SERVICES` | `ServerName`, `EndpointPath`, `Version`, `ProtocolVersion`, `AuthenticationEnabled`, `AuthenticationMicroflow`, `ToolCount` |

What an agent references (its tools, model, knowledge bases and context entity),
what a consumed MCP service reads and calls (its endpoint constant and
credentials microflow) and what a published MCP service runs are also edges in `CATALOG.REFS`, so
`show callers` and `show impact` see them.

## Graph-Analysis Tables

The dependency graph (`CATALOG.REFS`, full refresh) is analysed by a family of
`graph_*` views and tables — god nodes, module coupling/cohesion, dead documents,
communities, cycles, layers, centrality, and the integration surface. The
community/cycle/layer/centrality tables are populated by `REFRESH CATALOG
COMMUNITIES` — a pass, not a build mode, so a full-mode catalog has them empty
until it runs and a query against one says so rather than returning `0 rows`.
See **[Graph Analysis](graph-analysis.md)** for the full reference and the
`mxcli graph-report` command.

Cycles come in two flavours, because they are two questions:
`CATALOG.GRAPH_CYCLES` for tangled **documents** and `CATALOG.GRAPH_MODULE_CYCLES`
for tangled **modules** — the second is not a rollup of the first, since modules
reference each other through documents that need form no cycle themselves.
`CATALOG.GRAPH_ANALYSIS_SCOPE` reports which reference kinds reach the computed
asset graph, which is what to check when a `graph_module_coupling` edge seems to
have no effect on cycles or layers.

```sql
select * from CATALOG.graph_god_nodes order by Degree desc limit 20;
select * from CATALOG.graph_module_coupling order by Edges desc;
select * from CATALOG.graph_module_cycles order by CycleSize desc;
list communities;
```

## Listing All Tables

To see the complete list of available tables in your catalog (which may vary by project and refresh level):

```sql
LIST CATALOG TABLES;
```

```bash
mxcli -p app.mpr -c "LIST CATALOG TABLES"
```

### Renamed tables

The integration and queue tables follow Studio Pro's document names. The old
names still answer as aliases, but `LIST CATALOG TABLES` shows only the new ones,
and `CATALOG.OBJECTS` reports the new `ObjectType` values:

| Table | Old name | `ObjectType` (old) |
|-------|----------|--------------------|
| `CATALOG.CONSUMED_REST_SERVICES` | `REST_CLIENTS` | `CONSUMED_REST_SERVICE` (`REST_CLIENT`) |
| `CATALOG.CONSUMED_REST_OPERATIONS` | `REST_OPERATIONS` | — |
| `CATALOG.CONSUMED_ODATA_SERVICES` | `ODATA_CLIENTS` | `CONSUMED_ODATA_SERVICE` (`ODATA_CLIENT`) |
| `CATALOG.PUBLISHED_ODATA_SERVICES` | `ODATA_SERVICES` | `PUBLISHED_ODATA_SERVICE` (`ODATA_SERVICE`) |
| `CATALOG.TASK_QUEUES` | `QUEUES` | `TASK_QUEUE` (`QUEUE`) |

A query that filters `OBJECTS` on an old `ObjectType` value returns no rows;
change it to the new value.
