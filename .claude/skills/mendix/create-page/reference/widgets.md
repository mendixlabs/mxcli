# Widget catalogue

Supporting reference for [create-page](../SKILL.md).

## Supported Widgets

### DYNAMICTEXT Widget

Display dynamic or static text:

```sql
-- Simple text
dynamictext heading (content: 'Heading Text', rendermode: H2)

-- Text bound to page parameter attribute (use $ParamName.Attribute)
-- This preserves the parameter reference for pages with multiple parameters of the same type
dynamictext productName (content: '$Product.Name', rendermode: H3)

-- Explicit template with page parameter binding
dynamictext greeting (content: 'Welcome, {1}!', contentparams: ({1} = $Customer.Name))

-- Template with attribute from current DataView context (simple attribute name)
dynamictext email (content: 'Email: {1}', contentparams: ({1} = Email))

-- Bind directly to an attribute of the surrounding DataView/ListView/Gallery
-- entity. `Attribute: X` is shorthand for `content: '{1}', contentparams: ({1} = X)`.
dynamictext title (Attribute: Title)
```

**ContentParams Reference Types:**
| Syntax | Context | Example |
|--------|---------|---------|
| `$ParamName.Attr` | Page parameter attribute | `$Product.Name` |
| `AttrName` | Current DataView/Gallery entity | `Name`, `Email` |
| `'literal'` | String literal expression | `'Hello'` |

**Formatting a parameter (Decimal / DateTime / Enum):** append a `format (…)`
block to a content parameter. Without it, a Decimal renders with the platform
default (e.g. `5068.38000000`).

```sql
-- Decimal: 2 decimals + thousands separator  ->  "5,068.38"
dynamictext amt (content: '{1}', contentparams: ({1} = Amount format (decimalPrecision: 2, groupDigits: true)))

-- DateTime: date + time, or a custom pattern
dynamictext due  (content: '{1}', contentparams: ({1} = DueOn format (dateFormat: DateTime)))
dynamictext day  (content: '{1}', contentparams: ({1} = DueOn format (dateFormat: Custom, customDateFormat: 'dd-MM-yyyy')))
```

| Format key | Applies to | Values |
|------------|-----------|--------|
| `decimalPrecision` | Decimal / Float | a non-negative integer, or `-1` for no fixed precision (what Studio Pro stores for it) |
| `groupDigits` | Decimal / Float | `true` \| `false` |
| `dateFormat` | DateTime | `Date` \| `DateTime` \| `Time` \| `Custom` |
| `customDateFormat` | DateTime | a pattern string, requires `dateFormat: Custom` |
| `enumFormat` | Enumeration | `Text` \| `Image` |

> The **`format` keyword is required** — a bare `(…)` after the value is
> ambiguous with a function call. Putting a format key at the **widget** level
> (e.g. `dynamictext x (…, decimalPrecision: 2)`) is an error (MDL-WIDGET18):
> formatting is per-parameter, so it must go inside the `contentparams` block.

> **Never leave a `{N}` placeholder unbound.** `content: '{1}'` with no
> `Attribute:`/`ContentParams:` is an orphaned template — `mxcli check` rejects it
> (MDL-WIDGET04), MxBuild fails with CE0720, and Studio Pro throws a
> NullReferenceException when the widget is opened. Bind every placeholder, or use
> a plain static `content: 'text'`.
>
> `{1} = <unbound>` is what `describe` prints for a parameter that exists but has
> no binding (building blocks are full of them). It parses back and writes the
> parameter unbound, so describe -> exec round-trips — but mxbuild still reports
> CE0402 "No value specified." until it is bound. Do not author it in new MDL.

### LABEL Widget

Studio Pro's Label widget (`Forms$Label`) — a fixed caption. Stock marketplace
modules still carry it (Administration's `Account_Edit`, the Feedback module), so
`describe page` emits it; for new text prefer `dynamictext`.

```sql
label label4 (content: 'Attachment', class: 'text-semibold')
```

Do not write `statictext`: it stores `Forms$Text`, a type Mendix 11 cannot load
(MDL-WIDGET29).

### ACTIONBUTTON Widget

Create a button with action binding:

```sql
actionbutton widgetName (caption: 'Caption', action: ACTION_TYPE [, buttonstyle: style] [, icon: 'Module.IconCollection.IconName'])
```

`icon:` names an icon inside an icon collection — `Module.Collection.IconName`,
e.g. `'Atlas_Core.Atlas_Filled.pencil'`. Browse what a project has with
`list icon collections` and `describe icon collection Atlas_Core.Atlas_Filled`.

A wrong icon name is a **build error** (CE1613, *"The selected custom icon … no
longer exists"*), so check it before building:

```bash
mxcli check script.mdl -p app.mpr --references
```

That resolves every icon reference against the project's collections and
suggests near matches for a typo. It needs `-p` — the collections are documents
in the project, so a plain `mxcli check` cannot see them.

Use `linkbutton` instead of `actionbutton` for a button rendered as a link (same
properties). Both accept an `icon:` — an **icon-collection** reference, e.g.
`icon: 'Atlas_Core.Atlas_Filled.pencil'` (the modern Atlas icon set). The name
must exist in the icon collection or MxBuild rejects it (CE1613).

**Find valid icon names** — don't guess (icons have non-obvious names: it's
`add`, not `plus`). List them:

```
list icon collections;                              -- the project's icon sets
describe icon collection Atlas_Core.Atlas_Filled;   -- every icon + its reference form
```

**Action Bindings:**
- `action: nothing` - Deliberately no action (a decorative button, a card that is not clickable)
- `action: save changes` - Save changes to object
- `action: save changes close page` - Save and close page
- `action: cancel changes` - Cancel changes
- `action: close page` - Close the page
- `action: delete` - Delete the enclosing data container's object
- `action: delete $grid1` - Delete grid1's selection: the form for a button in a data grid's `controlbar`, which has no context object (bare `delete` there is CE7005; check reports MDL-PAGEDEL01). The grid needs `itemSelection: Single` or `Multi`, or mx check reports CE7001. `delete $Param` deletes an object parameter of the page or snippet
- `action: call microflow Module.MicroflowName` - Call microflow
- `action: call microflow Module.MicroflowName(Param = $value)` - Call microflow with parameters
- `action: call nanoflow Module.NanoflowName` - Call nanoflow (client-side)
- `action: call nanoflow Module.NanoflowName(Param = $value)` - Call nanoflow with parameters
- `action: call microflow Module.Delete(Obj = $currentObject) with (Confirmation: 'Delete this?', ProgressBar: Blocking)` - Ask for confirmation and show a progress bar. The `with ( … )` settings: `DisabledDuringExecution` (any action, default `true`), `ProgressBar` (`None`/`NonBlocking`/`Blocking`), `ProgressMessage`, `Confirmation`, `ProceedCaption`, `CancelCaption` (flow calls), `Asynchronous`, `FormValidations` (`All`/`Widget`/`None`, microflow calls only)
- `action: call microflow Module.GetVehicle returns (Brand = $ActionReturnValue/Brand, $result = $ActionReturnValue)` - Map the flow's return value back onto the page (Studio Pro's "Return value mappings", Mendix 11.5+). Target = source: a bare target is an attribute of the enclosing data container's object (needs 11.15 — mx 11.13/11.14 report CE7006), `$name` a page variable; the source is `$ActionReturnValue`, `$ActionReturnValue/Attr` or an expression. Goes before `with ( … )`
- `action: open link 'https://example.com'` - Open a fixed web address
- `action: open link $currentObject/URL` - Open the address held in an attribute of the enclosing data container's object (inside a data container only; not over an association)
- **Every parameter needs an argument, or an enclosing data container of its
  type.** A flow called with a parameter nothing fills is **CE1571**; `mxcli
  check -p` reports it. This is the same on every widget that takes an action,
  a clickable `container` included.
- `action: show page Module.PageName` - Navigate to page
- `action: show page Module.PageName(Param = $value)` - Navigate with parameters
- `action: create object Module.Entity then show page Module.PageName` - Create and navigate
- **A `show page` argument must be the context object, and there has to BE one.**
  Mendix takes the page argument from the enclosing data widget, so the only
  spellings that mean anything are `$currentObject` or the name of the variable
  that widget is bound to (`datasource: $Customer` → `(Customer = $Customer)` is
  fine). Naming any other variable is refused as **MDL-PAGEARG01** — it used to be
  accepted and silently opened the page with the context object anyway.
- **The exception is a parameter of the page or snippet itself.** `(Item = $Item)`
  where `$Item` is the document's own entity parameter is bound BY NAME — Studio
  Pro stores an explicit mapping for it — so it works anywhere, including on a
  button outside every data widget (mendixlabs/mxcli#1403).
- **Outside a data widget nothing else is left**, so a button sitting on the page
  itself (or in a plain `container`/`layoutgrid`) may pass no other argument — not
  `$currentObject`, not a literal, not a variable that is no parameter of the
  document. There is no context object there for Mendix to infer, and the page
  opens with nothing: mxbuild reports **CE1571** per parameter of the target page.
  MDL-PAGEARG01 refuses that too (mendixlabs/mxcli#1029). To open a parameterised
  page with anything else from such a button, call a microflow that does
  `show page Module.Page(Param = $value)`.
- **The list above is the whole vocabulary, and a keyword without its argument is
  not in it.** `action: open link` with no URL, `action: show page` with no page,
  `action: call microflow` with no name — each is **MDL-WIDGET28**. Until
  mendixlabs/mxcli#1062 these were written as a widget with *no action at all*:
  it rendered, carried its caption, and did nothing, while `mxcli check`, `exec`
  and mxbuild all reported success, because a no-action widget is legal Mendix.
  An invented keyword (`action: totally_made_up`) did the same. Use
  `action: nothing` when a control really is meant to be inert, so a dead one
  always means a mistake.
- The same forms serve `onclick:` (an alias of `action:`), `onchange:`, and a
  textbox's `OnEnterKeyPress:` (Studio Pro's "On enter key press" — a search box
  that searches on Enter). Only a textbox has that one; on a textarea or any
  other widget it is refused, because Mendix stores it nowhere else.
- Every input widget also takes `OnEnter:` and `OnLeave:` — Studio Pro's "On
  enter" / "On leave", focus moving into and out of the widget (not the Enter
  key) — with the same forms.

**Button Styles:** `default`, `primary`, `success`, `info`, `warning`, `danger`, `inverse`
- Case-insensitive (`primary` and `Primary` both work).
- These are the only values Mendix recognizes — anything else (a typo, or `secondary`/`link`, which Mendix has no button style for) is rejected by `mxcli check` (MDL-WIDGET02). Previously an unknown value was silently rendered as `btn-default`.
- A **pluggable** widget that declares a property of its own named `buttonStyle` (PlatformDesignSystem's `pdsbutton`: `fill`, `fillBlue`, `outline`, …) takes its own values instead; the same holds for its own `caption`, `label`, `icon` and `tooltip` — in `create page`, `alter page … set` and `check` alike. `mxcli describe page` prints them as the widget stores them.

**Examples:**
```sql
-- Save with style
actionbutton btnSave (caption: 'Save', action: save changes, buttonstyle: primary)

-- Navigate with parameter (inside DATAVIEW)
actionbutton btnEdit (caption: 'Edit', action: show page Module.EditPage(Product = $Product))

-- Navigate with $currentObject (inside DATAGRID column)
actionbutton btnEdit (caption: 'Edit', action: show page Module.EditPage(Product = $currentObject))

-- Call microflow with page/dataview parameter
actionbutton btnProcess (caption: 'Process', action: call microflow Module.ACT_Process(Order = $Order), buttonstyle: success)

-- Call microflow with $currentObject (inside DATAGRID/LISTVIEW column)
actionbutton btnDelete (caption: 'Delete', action: call microflow Module.ACT_Delete(Target = $currentObject), buttonstyle: danger)

-- Create object and show page
actionbutton btnNew (caption: 'New', action: create object Module.Product then show page Module.Product_Edit, buttonstyle: primary)
```

**Using `$currentObject`:**
Use `$currentObject` inside DATAGRID, LISTVIEW, or GALLERY columns to reference the current row's object. This is typically used in columns with `ShowContentAs: customContent` for action buttons.

### LISTVIEW Specialization Templates

A List View over a **generalization** can render a different body per
specialization. The template is identified by the entity it renders — it has no
name, which is why the keyword takes `for` and a qualified entity:

```sql
listview vehicleListView (datasource: database from Pages.Vehicle) {
  -- the default body: used for an object no template matches
  dynamictext defaultVehicle (content: '{1} {2}', contentparams: ({1} = Brand, {2} = Model))

  template for Pages.Bus {
    dynamictext busLabel (content: 'Bus, capacity {1}', contentparams: ({1} = PassengerCapacity))
  }
  template for Pages.Truck {
    dynamictext truckLabel (content: 'Truck, max load {1} kg', contentparams: ({1} = MaxLoadKg))
  }
}
```

Rules:

- The entity must be the list view's entity **or a specialization of it**. A
  template for an unrelated entity can never match, so it is refused.
- **At most one template per entity.**
- Templates keep their **source order** — Mendix stores and matches in that
  order, so it is authored, not derived, and DESCRIBE emits them as stored.
- Inside a template the context object **is the specialization**, so an
  attribute only that specialization has resolves there (`PassengerCapacity` on
  `Pages.Bus` above, which `Pages.Vehicle` does not have).

Do not confuse this with a **Gallery's** `template <name>`, which is a named
content slot, not a per-specialization body.

### LINKBUTTON Widget

Similar to ActionButton but rendered as link:

```sql
linkbutton linkName (caption: 'Caption', action: ACTION_TYPE)
```

### LAYOUTGRID Widget

Create responsive grid layout:

```sql
layoutgrid gridName {
  row {
    column (desktopwidth: 8) {
      -- Nested widgets
    }
    column (desktopwidth: 4) {
      -- Nested widgets
    }
  }
}
```

**Column Width Properties:**

| Property | Values | Default | Description |
|----------|--------|---------|-------------|
| `desktopwidth` | 1-12 or `autofill` | `autofill` | Desktop column width |
| `tabletwidth` | 1-12 or `autofill` | auto | Tablet column width |
| `phonewidth` | 1-12 or `autofill` | auto | Phone column width |

```sql
column (desktopwidth: 8, tabletwidth: 6, phonewidth: 12) { ... }
```

**Row visibility:** a `row` takes `Visible:` in the same forms as a widget
(an expression, `false`, or `Attr in (…)`) and DESCRIBE prints it. A layout-grid
**column has no visibility** in Mendix (`Forms$LayoutGridColumn` stores none), so
`Visible:` on a column inside a row is dropped — check warns (MDL-WIDGET07). Put
the condition on the row, or wrap the column's content in a `container (Visible: …)`.

```sql
mdl 1;
create page MyMod.Order_Detail (Title: 'Order', Layout: Atlas_Core.Atlas_Default, Params: ( $Order: MyMod.Order )) {
  layoutgrid lg {
    row (Visible: $Order/Outcome != empty) {
      column (desktopwidth: autofill) {
        dynamictext outcome (content: 'Outcome', rendermode: H3)
      }
    }
  }
};
```

Example:
```sql
layoutgrid mainGrid {
  row {
    column (desktopwidth: 8) {
      dynamictext heading (content: 'Main Content', rendermode: H3)
    }
    column (desktopwidth: 4) {
      dynamictext sideHeading (content: 'Sidebar', rendermode: H3)
    }
  }
}
```

### TABLE Widget

The classic layout table (`Forms$Table`): a grid of cells with one width per
column. It is a layout widget, not a data grid. Rows and cells have no name;
a cell lands in the next free slot of its row, skipping slots a row span from
above already covers (as in HTML), and every slot must be covered exactly once.

```sql
table table1 (ColumnWidths: [20, 30, 50]) {
  row {
    cell (Header: true) { label l1 (Content: 'Name') }
    cell { textbox tbName (Attribute: Name) }
    cell (RowSpan: 2) { textarea taNotes (Attribute: Notes) }
  }
  row (Visible: roles (Shop.Admin)) {
    cell (ColSpan: 2) { dynamictext t1 (Content: 'Admins only') }
  }
}
```

| Element | Properties |
|---------|------------|
| `table` | `ColumnWidths` (one whole number per column; default: equal shares of 100), `WidthUnit` (`Weight` default, `Pixels`), `Class`, `Style`, `DesignProperties`, `Visible` |
| `row` | `Class`, `Style`, `DynamicClasses`, `DesignProperties`, `Visible` |
| `cell` | `Header` (`true` for a header cell), `RowSpan`, `ColSpan`, `Class`, `Style`, `DynamicClasses`, `DesignProperties` |

`describe` prints each cell's ALTER PAGE address, `cell(row, column)`, as a
trailing comment.

### DATAGRID Widget

Display list of objects using DataGrid widget:

```sql
datagrid gridName (
  datasource: database from Module.Entity where [condition] sort by attributename asc|desc,
  selection: Multi
) {
  column (attribute: attributename, caption: 'Label')
}
```

> **Reserved keyword attribute names:** If the attribute name is a reserved MDL keyword (e.g. `Status`, `Type`), quote it. A column takes no name (Mendix stores none), so there is no widget name to choose:
> ```sql
> column (attribute: "Status", caption: 'Status')
> column (attribute: "Type", caption: 'Type')
> ```

**Column Properties:**

| Property | Values | Default | Description |
|----------|--------|---------|-------------|
| `attribute` | attribute name | (required) | Attribute binding |
| `caption` | string | attribute name | Column header text |
| `Alignment` | `left`, `center`, `right` | `left` | Text alignment |
| `WrapText` | `true`, `false` | `false` | Wrap text in cell |
| `Sortable` | `true`, `false` | `true` (if attribute), `false` (if not) | Can sort column |
| `Resizable` | `true`, `false` | `true` | Can resize column |
| `Draggable` | `true`, `false` | `true` | Can reorder column |
| `Hidable` | `yes`, `hidden`, `no` | `yes` | Can hide column |
| `ColumnWidth` | `autofill`, `autoFit`, `manual` | `autofill` | Column width mode |
| `Size` | integer (weight) | `1` | A **relative weight, not pixels** — only under `ColumnWidth: manual`. Data grid 2 renders it as `<Size>fr` beside `1fr` for every `autoFill` column, so `Size: 220` takes 220 shares of the free width against one share per autoFill column: the others collapse (mendixlabs/mxcli#1519). Use small ratios (`Size: 2` = twice an autoFill column). For a width in pixels use `minWidthLimit` below. Any width but manual hides `Size`, so it must stay `1` (CE0463 otherwise): an `ALTER PAGE … SET (ColumnWidth: autoFill)` puts it back at `1` itself, and `SET (ColumnWidth: autoFill, Size: 220)` is refused |
| `minWidth` | `auto`, `minContent`, `manual` | `auto` | Only under `ColumnWidth: autoFit`, which renders `minmax(<minimum>, auto)`: `manual` takes the minimum from `minWidthLimit` |
| `minWidthLimit` | integer (px) | `100` | The minimum width **in pixels**, under `ColumnWidth: autoFit, minWidth: manual` — the pixel option `Size` is not |
| `visible` | expression string | `true` | Column-level visibility — hides/shows the whole column, so use page variables, NOT `$currentObject` (per-object widget visibility is different — see "Conditional Visibility and Editability") |
| `DynamicCellClass` | expression string | (empty) | Dynamic CSS class per cell |
| `tooltip` | text string | (empty) | Cell tooltip text |

Only non-default column properties appear in `describe page` output.

**Dynamic-text columns (`ShowContentAs: dynamicText`):** a column can render its cell as a formatted text template instead of a bare attribute — the same `Content` / `ContentParams` / `format (...)` syntax as a `dynamictext` widget (see below). The column needs no `Attribute`; give it a `Caption` for the header.

```sql
datagrid gridName (datasource: database from Module.Entity) {
  -- Decimal with 2 decimals + thousands separator: renders e.g. "Amt: -1,234.50"
  column (
    Caption: 'Amount',
    ShowContentAs: dynamicText,
    Content: 'Amt: {1}',
    ContentParams: ({1} = Amount format (decimalPrecision: 2, groupDigits: true))
  )
  column (attribute: DueOn, caption: 'Due')
}
```

The `format (...)` block accepts `decimalPrecision`, `groupDigits`, `dateFormat` (`Date` / `DateTime` / `Time` / `Custom`), `customDateFormat`, and `enumFormat` (`Text` / `Image`). Formatting is applied by Mendix only to **attribute-bound** parameters — bind the bare attribute (`Amount`), not `toString(...)`. A parameter or data view attribute (`{1} = $Order.Total`) binds the same way. mxcli releases before #823 stored it as `toString($Order/Total)`, and an mdl 0 script warns MDL-V1-TEMPLATEATTR where the output changed. Write `{1} = toString($Order/Total)` to keep the unformatted text: any expression is stored as written.

```sql
column (
  attribute: Price, caption: 'Unit Price',
  Alignment: right, WrapText: true,
  Sortable: false, Resizable: false,
  Hidable: hidden,
  ColumnWidth: manual, Size: 2,      -- a weight: twice an autoFill column
  DynamicCellClass: if($currentObject/Price > 100) then 'highlight' else '' ,
  tooltip: 'Price in USD'
)
```

**Associated-attribute columns:**

A column can bind an attribute *over an association*, not just an own-entity
attribute — use a bare association path `Assoc/Attr`:

```sql
datagrid dgOrders (datasource: database from Sales.Order) {
  column (attribute: Number, caption: 'Order #')
  column (attribute: Order_Customer/Name, caption: 'Customer')  -- associated attr
}
```

The association name is bare (resolved against the grid's entity module);
multi-hop paths (`A/B/Attr`) are supported. Module-qualified associations
(`Module.Assoc/Attr`) are **not** accepted — use the bare name.

**Custom Content Columns:**

Columns can contain nested widgets instead of attribute bindings. These build
correctly on the default engine (mxbuild-verified, 0 errors) — an earlier CE0463
(column property ordering) was fixed:

```sql
column (caption: 'Actions') {
  actionbutton btnView (caption: 'View', action: close page)
}
```

**Supported Datasource Types:**

| Syntax | Description |
|--------|-------------|
| `datasource: database from Module.Entity` | Direct database query |
| `datasource: $Variable` | Variable bound (requires DATAVIEW parent with entity) |
| `datasource: microflow Module.GetData` | Microflow datasource with **no parameters** — the name alone |
| `datasource: microflow Module.GetData(Param = $Param)` | Microflow datasource **with** parameters — one **named** argument per parameter, required. Mendix does not auto-map an object in scope, so leaving it out is **CE1571**. The positional form `GetData($Param)` is refused: write `Param = …` naming the parameter |
| `datasource: microflow Module.GetData with (FormValidations: None)` | The source call's FormValidations (`All` default, `Widget`, `None`) — the only setting a data source takes; the others are an action's and are refused |
| `datasource: nanoflow Module.GetData` | Nanoflow datasource (client-side, no server roundtrip) — same rule: the name alone only when it takes no parameters |
| `datasource: selection widgetName` | Listen to selection from another widget |
| `datasource: association path` | Retrieve by association from context (ByAssociation) |
| `datasource: $currentObject/Module.Assoc` | Sugar for `association` — same semantics, reads more naturally |
| `datasource: $Param/Module.A1/Module.E1/Module.A2/Module.E2` | Over several associations: one hop each, its destination entity optional (`$Param/Module.A1/Module.A2` derives it). `describe` prints every destination for more than one hop, since Studio Pro may store a specialization of an end |
| `datasource: database from $Ctx/Module.Assoc/Module.Entity [where …] [sort by …] [search by …]` | **List view only.** A *database* retrieve of what the association reaches — keeps XPath, sort and search, which the association source above does not have. Name the entity after each association (it may be a specialization of the association's end) |

> **A list widget needs an association that yields a list.** A list view, data grid or gallery over `$currentObject/M.Assoc` is CE8812 ("A grid association path must result in a list") when the association is a Reference followed from its FROM entity, or a Reference with owner Both from either end (one-to-one). Use a data view for the single object, or a ReferenceSet. `check` reports it as MDL-ASSOCDS01. The reverse of a default Reference (from the TO entity) is a list and fine.

> **A view entity's association is one-way for a page.** The association a view entity derives from its OQL (`select c.ID as Stats_Customer`) can be followed from the view entity only. A data source that follows it from the entity it points at, in any widget and at any hop (`database from $currentObject/M.Stats_Customer/M.Stats`, `$currentObject/M.Stats_Customer`), is CE8812 "Entity 'M.Customer' has no association 'M.Stats_Customer'". Query the view entity instead: `datasource: database M.Stats where [M.Stats_Customer = $currentObject]`. `check` reports it as MDL-ASSOCDS02. A microflow `retrieve … from $Cust/M.Stats_Customer` is accepted.

> **Each hop starts where the path is.** The first association must have the context entity (or a generalization of it) at one end, and each later one the entity the previous hop arrives at. `$Order/M.Flag_Account/M.Flag` from an Order names an association between Flag and Account, which cannot be followed from an Order; `check` reports it as MDL-ASSOCDS03 and `exec` refuses it.

**With WHERE and SORT BY (inline in DataSource):**
```sql
datagrid dgActive (
  datasource: database from Module.Product where [IsActive = true] sort by Name asc
) {
  column (attribute: Name, caption: 'Name')
  column (attribute: Price, caption: 'Price')
}
```

**Complex WHERE conditions:**
```sql
datagrid dgFiltered (
  datasource: database from Module.Product
    where [IsActive = true and contains(Code, 'a') and Price > 10] or [Stock < 2]
    sort by Name asc, Price desc
) {
  column (attribute: Name, caption: 'Name')
}
```

**Paging Properties:**

| Property | Values | Default | Description |
|----------|--------|---------|-------------|
| `PageSize` | Any positive integer | 20 | Number of rows per page |
| `Pagination` | `buttons`, `virtualScrolling`, `loadMore` | `buttons` | Paging mode |
| `PagingPosition` | `bottom`, `top`, `both` | `bottom` | Position of paging controls |
| `ShowPagingButtons` | `always`, `auto` | `always` | When to show paging buttons |

```sql
-- Paging buttons above and below, 25 rows per page
datagrid dgProducts (
  datasource: database Module.Product,
  PageSize: 25,
  PagingPosition: both
) {
  column (attribute: Name, caption: 'Name')
}

-- Virtual scrolling (no paging buttons)
datagrid dgLargeList (
  datasource: database Module.Product,
  PageSize: 50,
  Pagination: virtualScrolling
) {
  column (attribute: Name, caption: 'Name')
}
```

Only non-default paging properties appear in `describe page` output.

### DATAVIEW Widget

Display single object with nested input widgets:

```sql
dataview dvName (datasource: $VariableName) {
  -- Nested input widgets
  textbox txtName (label: 'Name', attribute: Name)
  textarea txtDescription (label: 'Description', attribute: description)

  footer {
    actionbutton btnSave (caption: 'Save', action: save changes, buttonstyle: primary)
    actionbutton btnCancel (caption: 'Cancel', action: cancel changes)
  }
}
```

### Input Widgets

Input widgets must be inside a DATAVIEW context. Use `attribute:` to bind to attributes:

**TEXTBOX** - Single-line text input:
```sql
textbox txtName (label: 'Label', attribute: attributename)
```

**TEXTAREA** - Multi-line text input:
```sql
textarea txtDescription (label: 'Description', attribute: description)
```

**CHECKBOX** - Boolean checkbox:
```sql
checkbox cbActive (label: 'Active', attribute: IsActive)
```

**RADIOBUTTONS** - Boolean or enum selection:
```sql
radiobuttons rbStatus (label: 'Status', attribute: status)
```

**FILEMANAGER** - Upload or download a file (the classic `Forms$FileManager`):
```sql
-- The data view's object must be a System.FileDocument specialization — the
-- widget binds no attribute. Outside a data container `check` refuses it
-- (MDL-WIDGET45); on another entity `exec` does. Both are mxbuild's CE6810.
dataview dvUpload (DataSource: $Upload) {
  filemanager fileManager1 (label: 'Excel file', Type: Upload, MaxFileSize: 10, AllowedExtensions: '.xlsx')
}
```
`Type` is `Upload`, `Download` or `Both` (default); `MaxFileSize` is in megabytes (default 5);
`AllowedExtensions` is empty (any file) by default; `ShowFileInBrowser: true` opens a downloaded
file in the browser rather than saving it. Omitted properties take Studio Pro's defaults.
Change an existing one with `alter page … { set (MaxFileSize: 20, AllowedExtensions: '.xlsx') on fileManager1; }`.
For the pluggable File Uploader (`fileuploader`, attachments to an association) see the
custom-widgets skill.

**DATEPICKER** - Date/time selection:
```sql
datepicker dpCreated (label: 'Created Date', attribute: CreatedDate)
-- DateFormat is the picker's MODE: Date (default), Time, DateTime, or Custom.
-- A time-of-day or date-and-time field needs Time / DateTime, or it renders date-only.
datepicker dpStart (label: 'Start', attribute: StartTime, DateFormat: DateTime)
datepicker dpAt (label: 'At', attribute: StartTime, DateFormat: Custom, CustomDateFormat: 'dd-MM-yyyy HH:mm')
```
`CustomDateFormat` needs `DateFormat: Custom` (written alone it is refused — it would
never apply), and `DateFormat: Custom` needs a non-empty pattern (mxbuild CE0493).
A pattern beside another explicit DateFormat is accepted: Studio Pro keeps it when the
format is switched away from Custom, and `describe` prints it. Change an existing
picker with `alter page … { set (DateFormat: DateTime) on dpStart; }`.

**TEXTBOX numeric formatting** — on a Decimal/Integer/Long attribute:
```sql
textbox tbAmount (label: 'Amount', attribute: Amount, DecimalPrecision: 2, GroupDigits: true)
```
A text box binds no dates (CE2421), so it does not take `DateFormat`: under `mdl 1;`
it is refused (MDL-WIDGET52), as on any widget other than a date picker.

**COMBOBOX** - Combo box (pluggable widget):
```sql
-- Enumeration mode (attribute is an enum type):
combobox cbCountry (label: 'Country', attribute: Country)
-- WRONG: enumeration mode on any other type — a Boolean included — is CE7247
-- "Only attributes of type Enumeration are allowed here." (MDL-WIDGET39 with -p).
-- For a Boolean use `checkbox` or `radiobuttons`.

-- Association mode: bind a reference. Requires the option DataSource (the target
-- entity whose objects fill the dropdown) AND a CaptionAttribute (display value).
-- The reference can be given as `Association:` or, equivalently, `attribute:`.
combobox cmbCustomer (label: 'Customer', Association: Order_Customer, datasource: database MyModule.Customer, CaptionAttribute: Name)
-- WRONG: `combobox (Association: X)` with no datasource — mxcli check errors
-- MDL-WIDGET16 (Mendix would otherwise drop the binding → CE0642).
-- WRONG: a datasource with no caption — also MDL-WIDGET16, CE0642
-- "Property 'Caption' is required." An expression caption works instead of
-- CaptionAttribute, but needs BOTH keys:
--   optionsSourceAssociationCaptionType: expression,
--   optionsSourceAssociationCaptionExpression: '$currentObject/Name'
-- Enumeration mode (no datasource) has no caption and needs none.

-- Database mode: options from a datasource of their own; the chosen option's
-- value is stored on an attribute of the enclosing object. Selected by naming
-- `optionsSourceDatabaseDataSource` — the generic `datasource:` clause selects
-- association mode instead. `Attribute:` is the target (String, Integer, Long
-- or Enumeration, else CE7247 — MDL-WIDGET39 with -p), `CaptionAttribute:` the
-- option caption, and `optionsSourceDatabaseValueAttribute:` the option's
-- attribute whose value is stored.
combobox cbCode (label: 'Code', optionsSourceDatabaseDataSource: microflow MyModule.DS_Codes,
  attribute: Code, CaptionAttribute: Name, optionsSourceDatabaseValueAttribute: Code)
-- WRONG: a target attribute with no value attribute — MDL-WIDGET16, CE0642
-- "Property 'Value' is required." Without `attribute:` the combo box only
-- selects and needs no value attribute. No caption is CE0642 'Caption', as in
-- association mode (expression caption: optionsSourceDatabaseCaptionType /
-- optionsSourceDatabaseCaptionExpression). `optionsSourceDatabaseItemSelection:
-- Multi` selects several and hides both the target and the value attribute.

-- Events, in every mode. `OnChange:` is the change action (the mode's own slot:
-- onChangeEvent, or onChangeDatabaseEvent in database mode); the other three
-- are named by their key. onChangeFilterInputEvent fires as the user types.
combobox cbCountry (label: 'Country', attribute: Country,
  OnChange: call microflow MyModule.ACT_CountryChanged,
  onEnterEvent: call nanoflow MyModule.NAV_Focus, onLeaveEvent: call nanoflow MyModule.NAV_Blur,
  onChangeFilterInputEvent: call microflow MyModule.ACT_Search)

-- Custom content: show more than one attribute per option. The block is the
-- MODE's slot — `optionssourceassociationcustomcontent` in association mode,
-- `optionssourcedatabasecustomcontent` in database mode — and its widgets bind
-- to the OPTION entity (here Customer), not to the object being edited.
combobox cmbCustomer (label: 'Customer', Association: Order_Customer, datasource: database MyModule.Customer,
  CaptionAttribute: Name, optionsSourceAssociationCustomContentType: 'yes') {
  optionssourceassociationcustomcontent {
    dynamictext txtOption (Content: '{1} ({2})', ContentParams: ({1} = Name, {2} = City))
  }
}
-- The block with the type left out writes 'yes'; 'listItem' shows the content
-- in the list only.
-- WRONG: the other mode's block (MDL-WIDGET30 names the right one); any block
-- on an enumeration combo box, which has no custom content.
-- WRONG: the type 'yes' or 'listItem' with no block — MDL-WIDGET53, CE0642
-- "Property 'Custom content' is required."; a block under type 'no' — hidden,
-- never shown (CE0463), also MDL-WIDGET53.
```

**BARCODESCANNER** - Barcode scanner (pluggable widget): `Attribute:` receives
the scanned value; `onDetect:` runs once a code is detected.
```sql
barcodescanner bsCode (attribute: Code, onDetect: call microflow MyModule.ACT_Scanned)
```
To read only some formats, set `useAllFormats: false` and list each format as a
`barcodeformat` block — the `barcodeFormats` object list, which is required once
`useAllFormats` is off (CE0642). Never as a property value (MDL-WIDGET27):
```sql
barcodescanner bsCode (attribute: Code, useAllFormats: false) {
  barcodeformat f1 (barcodeFormat: 'QR_CODE')
  barcodeformat f2 (barcodeFormat: 'EAN_13')
}
```

### DataView with Form Layout

```sql
dataview dataView1 (datasource: $Customer) {
  textbox txtName (label: 'Name', attribute: Name)
  textbox txtEmail (label: 'Email', attribute: Email)
  textarea txtAddress (label: 'Address', attribute: Address)
  combobox cbStatus (label: 'Status', attribute: status)
  checkbox cbActive (label: 'Active', attribute: IsActive)
  datepicker dpCreated (label: 'Created', attribute: CreateDate)

  footer {
    actionbutton btnSave (caption: 'Save', action: save changes, buttonstyle: primary)
    actionbutton btnCancel (caption: 'Cancel', action: cancel changes)
  }
}
```

**Form Orientation (label placement):** the DataView's Studio Pro "Form
Orientation" radio is stored as `LabelWidth` in BSON. Specify either form in MDL:

```sql
dataview dv (datasource: $Customer, FormOrientation: Vertical)    -- label above
dataview dv (datasource: $Customer, FormOrientation: Horizontal)  -- label beside (default, LabelWidth=3)
dataview dv (datasource: $Customer, LabelWidth: 4)                -- explicit, 0..12 columns of 12
```

`LabelWidth: 0` ⇔ `FormOrientation: Vertical`. If both are given, `LabelWidth` wins.

**Footer (`showFooter`):** a `footer { … }` block turns the footer on by itself, so
the property is only needed when the two would disagree:

```sql
dataview dv (datasource: $Customer, showFooter: true)              -- empty footer, shown
dataview dv (datasource: $Customer, showFooter: false) {           -- widgets declared, hidden
  footer { dynamictext t (content: 'hidden') }
}
```

An explicit `showFooter` wins over the block in both directions, and hiding a footer
never discards its widgets.

### GALLERY Widget

Display items in card layout with selection and responsive columns:

```sql
gallery galleryName (
  datasource: database from Module.Entity sort by Name asc,
  selection: Single,
  DesktopColumns: 3,
  TabletColumns: 2,
  PhoneColumns: 1
) {
  template {
    dynamictext name (content: '{1}', contentparams: ({1} = Name), rendermode: H4)
    dynamictext email (content: '{1}', contentparams: ({1} = Email))
  }
}
```

**With Filter:**
```sql
gallery productGallery (datasource: database Module.Product, selection: single) {
  filter {
    textfilter searchName (attribute: Name)
  }
  template {
    dynamictext prodName (content: '{1}', contentparams: ({1} = Name), rendermode: H4)
    dynamictext prodCode (content: 'SKU: {1}', contentparams: ({1} = Code))
  }
}
```

**With a row action** — a click on a card runs an action. The Gallery calls a
row click *ambiguous* when the gallery also selects on a single click (its
default), and `mx check` fails the page; `check` reports that as MDL-WIDGET36
under `mdl 1;` (warning MDL-V1-GALLERYCLICK without the header). Say which one
the click means:
```sql
-- the click is the action; nothing is selected
gallery cards (datasource: database Module.Product, selection: None,
  onClick: call nanoflow Module.ACT_OpenProduct(Product = $currentObject)) {
  template { dynamictext name (content: '{1}', contentparams: ({1} = Name)) }
}
-- keep the selection, run the action on a double click
gallery cards (datasource: database Module.Product, selection: Single, onClickTrigger: double,
  onClick: call nanoflow Module.ACT_OpenProduct(Product = $currentObject)) {
  template { dynamictext name (content: '{1}', contentparams: ({1} = Name)) }
}
```
`onSelectionChange:` and `onConfigurationChange:` take an action the same way.

**An enumeration setting takes one of the widget's keys** — `onClickTrigger`
is `single` or `double`, `pagination` is `buttons`, `virtualScrolling` or
`loadMore`; `describe widget type <keyword>` lists every property's keys. Any
case is accepted and written as the key (the widget compares keys exactly: a
stored `Double` matched neither trigger, so the row action never ran). A value
the widget declares no key for is refused under `mdl 1;` (MDL-WIDGET08), and
written as given with the MDL-V1-WIDGETENUM warning without the header.

### Filter Widgets

A filter widget lives in one of two places: **inside a DATA GRID column's own braces**,
where it filters that column, or inside a **GALLERY FILTER container**, where it filters
the whole list. The widgets below are the same either way:

```sql
datagrid dg (datasource: database Module.Entity) {
  column (attribute: Name) { textfilter f1 }   -- the grid form
}

gallery g (datasource: database Module.Entity) {
  filter { textfilter f1 }                             -- the gallery form
}
```

**TEXTFILTER** - Text search filter:
```sql
-- Simple binding to single attribute
textfilter searchName (attribute: Name)

-- Multiple attributes with explicit list
textfilter textFilter1 (attributes: [Module.Entity.Name, Module.Entity.Code, Module.Entity.Description])

-- With filter type
textfilter textFilter1 (attributes: [Module.Entity.Description], filtertype: startsWith)
```

**FilterType Options:**
- `contains` (default) - Matches if attribute contains text
- `startsWith` - Matches if attribute starts with text
- `endsWith` - Matches if attribute ends with text
- `equal` - Exact match

**NUMBERFILTER** - Numeric range filter:
```sql
numberfilter priceFilter (attributes: [Module.Entity.Price])
```

**DATEFILTER** - Date range filter:
```sql
datefilter datefilter (attributes: [Module.Entity.CreateDate])
```

Any filter's attribute can be read **over associations** from the grid's entity, one
or more hops, as a column's can — Studio Pro's "Filter attributes → Custom → path":

```sql
controlbar {
  textfilter tfCustomer (attrChoice: linked, Attributes: [Booking_Customer/Name])
  textfilter tfRegion (attrChoice: linked, Attributes: [Booking_Customer/Customer_Region/Name])
}
```

A path that does not resolve from the grid's entity is refused by `check` and `exec`.

**DROPDOWNFILTER** - Dropdown selection filter:
```sql
dropdownfilter statusFilter (attributes: [Module.Entity.Status])
```

It filters on **one** attribute (an enumeration or a Boolean), stored as the widget's
custom attribute (Studio Pro's "Attribute config: Custom"); listing two is refused
(MDL-WIDGET47) — use a `textfilter` for several. A bare `dropdownfilter f` takes the
attribute of the Data grid 2 column it sits in ("Auto"), so in a **gallery's**
`filter { … }` bar, which has no column, the attribute must be named.

`defaultValue:` preselects an option. It is an **expression returning a String**, and a
quoted MDL value is the expression's text, so the option goes in as a String literal
inside the quotes, even for a Boolean column:

```sql
column (Attribute: IsActive) { dropdownfilter ddfActive (defaultValue: '''true''') }
```

`defaultValue: 'true'` stores the Boolean expression `true`, and `'1'` or a bare name
like `'Open'` fail the same way: mxbuild reports CE0117 "Error(s) in expression." `check`
reports it as MDL-WIDGET49. `'empty'` (no preselection) is fine.

Filter by an **association** instead of an attribute — the options are the
associated objects. Giving the filter a `datasource:` (the OPTION list) selects
this mode; all three parts are required:

```sql
column (attribute: Order_Customer/Name, caption: 'Customer') {
  dropdownfilter ddfCustomer (
    Association: Sales.Order_Customer,          -- the reference on the GRID entity
    datasource: database Sales.Customer,        -- the option list (associated entity)
    CaptionAttribute: Name                      -- what each option shows
  )
}
```

> **A column cannot bind the association itself.** `column c (attribute: Order_Customer)`
> is refused — Mendix has nowhere to store a reference in an attribute-typed widget
> property, and writing one anyway fails the build with CE1613 *"The selected attribute
> … no longer exists"*. To **show** a value from the associated object, traverse the
> reference (`attribute: Order_Customer/Name`); to **filter** by it, use the mode above.

### NAVIGATIONLIST Widget

Create a menu with action items:

```sql
navigationlist navName {
  item itemEdit (caption: 'Edit', action: show page Module.EditPage(entity = $EntityParameter))
  item itemDelete (caption: 'Delete', action: delete)
  item itemBack (caption: 'Back', action: close page)
}
```

### SNIPPETCALL Widget

Embed a reusable snippet:

```sql
-- Simple snippet call
snippetcall snippetName (snippet: Module.SnippetName)

-- With parameters
snippetcall actions (snippet: Module.EntityActions, params: (entity = $Param))
```

**A snippet call renders no element of its own** — the snippet's widgets are
inlined into the parent. So `Class`, `Style`, `DynamicClasses` and
`DesignProperties` on a `snippetcall` never reach the page: valid, `mx check`
clean, and silently useless (measured on Mendix 11.15). `mxcli check` warns
**MDL-WIDGET48** (also for `alter page … { set (Class: …) on <snippetcall> }` and
`alter styling` on one) and `mxcli lint` reports existing ones as **MPR013**.
Style a container instead — inside the snippet, or around the call:

```sql
container cNav (class: 'sidebar') {
  snippetcall scNav (snippet: Module.NavigationMenu)
}
```

**A parameter satisfied by the enclosing data context takes NO mapping.** Mendix
has no variable meaning "the surrounding context" — the correct model is the
*absence* of a mapping, which is what Studio Pro writes. So inside a DataView
bound to the parameter's entity, just omit `Params:`:

```sql
dataview dvOrder (datasource: $Order) {
  snippetcall scActions (snippet: MyModule.OrderActions)   -- parameter comes from dvOrder
}
```

`params: (Order = $currentObject)` means the same thing and produces the same
(empty) mapping. Naming a real page parameter or variable produces a real
mapping, as expected:

```sql
snippetcall scActions (snippet: MyModule.OrderActions, params: (Order = $Order))
```

Omitting `Params:` where the context is a *different* entity is still an error —
nothing there can satisfy the parameter.

### IMAGE / STATICIMAGE / DYNAMICIMAGE Widgets

Display images on pages:

```sql
-- Image with dimensions (responsive by default)
image imgLogo (width: 200, height: 100)
staticimage imgBanner (Image: 'MyModule.Images.banner', width: 400, height: 120)

-- Dynamic image (from entity data source, e.g. inside a DataView)
dynamicimage imgProduct (width: 300, height: 200)

-- Image without explicit dimensions
image imgIcon
```

**Properties:** `width: integer`, `height: integer`, `AlternativeText: 'text'`, `WidthUnit: pixels | percentage | auto`, `HeightUnit: pixels | percentage | auto`, `Responsive: true | false`, `DisplayAs: fullImage | thumbnail | icon`, `class: 'css'`, `style: 'css'`

#### `Image:` — which image a STATICIMAGE shows

`Image:` names an entry in an image collection, as the three-part qualified name
`Module.Collection.Image` — the same shape `Icon:` and the pluggable `image`
widget use, because all three are by-name references to the same `Images$Image`
element. `describe image collection Module.Images` lists the names.

Without it the widget is written with no reference and mxbuild reports
**CE0436 "No image selected."** Until mendixlabs/mxcli#1057 there was no way to
say it at all, so `describe page` marked every stored static image
`-- NOT re-executable` and the round trip dropped it.

```sql
staticimage imgAllSelected (Image: 'MyFirstModule.Images.gallery')
```

To repoint a stored one, `set` it in place — no REPLACE, so the widget keeps its
id. `DefaultImage:` on a `dynamicimage` works the same way, and `check
--references` resolves the name as it does for CREATE:

```sql
mdl 1;
alter page MyFirstModule.Portal {
  set (Image: 'MyFirstModule.Images.gear') on imgAllSelected;
};
```

`WidthUnit:`, `HeightUnit:` (`pixels` | `percentage` | `auto`) and
`Responsive: false` are written too. Leave them out for Studio Pro's defaults —
auto units and a responsive image — which `describe page` also omits, so a
round trip neither loses them nor invents them.

**CE0582** is reported for `staticimage` wherever it appears, by any app running
the React client — which Mendix added in **10.7**. A Mendix 11 app can still run the
classic client (Web UI → `UseOptimizedClient` is `No` or `MigrationMode`), where these
widgets build clean, and there MPR012 is an info-level "convert before switching" note
instead of a warning. The replacement is the pluggable `image`
widget, which takes the same `Image:`; Studio Pro offers the conversion from the
CE0582 error's context menu. mxcli still writes it, because round-tripping a
model that already contains one is the point — and `mxcli lint` reports it as
**MPR012** so a new page does not reach for it by accident. A page on a **native**
layout (e.g. `Atlas_Core.NativePhone_Default`) is not rendered by the React client:
mxbuild builds a `staticimage` there clean, and MPR012 stays silent on it.

#### `Image: $currentObject` — an uploaded image on the pluggable IMAGE

The pluggable `image` widget shows an uploaded image (an entity that extends
`System.Image`) by binding to the enclosing data container's object. Prefer it
to `dynamicimage`, which is CE0582 under the React client (mendixlabs/mxcli#1476):

```sql
dataview dvPhoto (DataSource: $Photo) {
  image imgPhoto (Image: $currentObject, DefaultImage: 'MyModule.Images.placeholder')
}
```

Outside a data container, or over an entity that is not an image, it is refused
(mxbuild: CE7247 "Widget expects entity of type System.Image."). `DefaultImage:`
is only valid together with `$currentObject`.

#### `DataSource:` — which object a DYNAMICIMAGE shows

A dynamic image shows the image held by an **object**, so it needs the entity
that object belongs to — reachable from the widget's context, which in practice
means the enclosing data container's entity:

```sql
listview lvPhoto (DataSource: database from MyModule.Photo) {
  dynamicimage imgPhoto (
    DataSource: database from MyModule.Photo,
    DefaultImage: 'MyModule.Images.placeholder',
    Width: 200, Height: 200
  )
}
```

**Without `DataSource:` the build fails with CE0489** ("Select an entity for the
data source of this dynamic image"). Every `dynamicimage` mxcli wrote before this
was missing it, so the widget could not build at all.

`DefaultImage:` is the fallback shown when the object carries no image, named the
same three-part way as `staticimage`'s `Image:`. `WidthUnit:`/`HeightUnit:`,
`Responsive: false`, `DisplayAs: thumbnail` and `OnClickType: enlarge` are all
written; leave them out for Mendix's defaults (auto, responsive, full size, no
enlarge), which `describe page` also omits.

CE0582 applies here too — the React client supports neither legacy image widget,
and the pluggable `image` widget is the replacement for both. `mxcli lint` reports
either as **MPR012**.

#### Setting Image Source (PLUGGABLEWIDGET syntax)

The IMAGE shorthand creates a pluggable Image widget. For advanced properties like image source, use PLUGGABLEWIDGET syntax:

| Mode | Property | Use Case |
|------|----------|----------|
| `datasource: image` | `imageObject` | Dynamic image from entity (default) |
| `datasource: imageUrl` | `imageUrl: 'path'` | Static image from URL or file path |
| `datasource: icon` | `imageIcon` | Icon-based image |

```sql
-- Static image from file (logos, branding)
pluggablewidget 'com.mendix.widget.web.image.Image' imgLogo (
  datasource: imageUrl,
  imageUrl: 'img/logo.svg',
  widthUnit: pixels, width: 48,
  heightUnit: pixels, height: 48
)

-- Update existing IMAGE via ALTER PAGE
alter page Mod.Home {
  replace imgLogo with {
    pluggablewidget 'com.mendix.widget.web.image.Image' imgLogo (
      datasource: imageUrl, imageUrl: 'img/logo_dark.svg',
      widthUnit: pixels, width: 48, heightUnit: pixels, height: 48
    )
  }
};
```

For theme images, use paths relative to `theme/web/` (e.g., `img/logo.svg` → `theme/web/img/logo.svg`).

**A per-row image URL comes from the entity, three ways.** `imageUrl` is a text
template, so it takes any of these spellings:

```sql
-- named placeholder: shortest form for a single attribute
pluggablewidget 'com.mendix.widget.web.image.Image' cardImage (
  datasource: imageUrl, imageUrl: '{PictureUrl}'
)

-- numbered placeholders + contentparams: needed for several values, or a format block
pluggablewidget 'com.mendix.widget.web.image.Image' cardImage (
  datasource: imageUrl,
  imageUrl: '{1}/{2}', contentparams: ({1} = BaseUrl, {2} = PictureUrl)
)

-- `<Name>Params`: the property's OWN parameters. `contentparams` is one list
-- shared by every template on the widget, so it cannot bind `imageUrl` and
-- `alternativeText` to different attributes; this can (ako/mxcli#575).
pluggablewidget 'com.mendix.widget.web.image.Image' cardImage (
  datasource: imageUrl,
  imageUrl: '{1}',        imageUrlParams: ({1} = PictureUrl),
  alternativeText: '{1}', alternativeTextParams: ({1} = Name)
)
```

The same companion works on any pluggable widget's text-template property — a
TreeNode's `headerCaption`, a Timeline's `title` / `description` /
`timeIndication` — under the property's own name + `Params`. Without it a
text-template property took literal text only, so it rendered the same string
on every row with `check`, `exec` and `mx check` all clean.

Every `{N}` must have a matching parameter — Mendix rejects a shortfall with
`CE0720` ("place holder index N is greater than …, the number of parameter(s)").
Parameters with no `{N}` to fill are reported by MDL-WIDGET21 rather than
dropped in silence.

### Buttons Have Visibility, Not Editability

`editable:` only exists on **input** widgets — Mendix gives exactly eleven page
widgets an editability setting (textbox, textarea, checkbox, datepicker,
dropdown, radiobuttons, referenceselector, inputreferencesetselector,
filemanager, imageuploader, and dataview). No button of any kind has one, so
`editable:` on a button is reported by MDL-WIDGET20 and does nothing.

To disable a button conditionally, hide it instead — buttons do support
conditional visibility — or put the condition in the microflow it calls:

```sql
actionbutton btnSubmit (
  caption: 'Submit', action: call microflow Mod.ACT_Submit,
  visible: $currentObject/Status = Mod.Status.Draft
)
```

### Inputs in a List View Need `editable: true` on the List View

A list view has an `Editable` of its own, default **false** (Mendix's default),
and its read-only context wins over `editable: Always` on an input inside it —
even inside a nested data view. Without it every input renders as a read-only
value, while `mx check` and the build stay clean. `mxcli check` reports this as
MDL-WIDGET31.

```sql
listview lvRows (datasource: database Mod.Row, editable: true) {
  textbox tName (label: 'Name', attribute: Name)
}
```

Write `true` unquoted: `editable: 'true'` is a string and is written false.

### Only a CONTAINER (or a Button) Can Be Clicked

`onclick:` is an alias for `action:`, and mxcli writes it for three widget kinds
only: `container`/`customcontainer` (`Forms$DivContainer.onClickAction`), the
buttons, and a `navigationlist` `item`. Anywhere else it parses, passes check,
is written, and reaches nothing — the rendered element has no handler and no
`role="button"`. MDL-WIDGET23 reports it rather than letting it go quiet.

Two shapes, two remedies:

- **Mendix models no click there at all** (`dataview`, `dynamictext`, `title`,
  the input widgets, `groupbox`, `tabcontainer`, `layoutgrid`, `snippetcall`) —
  put the action on a `container` inside the widget. A container renders with
  `tabindex="0" role="button"`, so it is the correct modelling, not a workaround.
- **Mendix models one but mxcli cannot write it yet** — nobody is in this group
  today. `listview`, `staticimage` and `dynamicimage` were, and their actions
  have been written since ako/mxcli#512; MDL-WIDGET23's second message survives
  so the next such gap has a sentence, not because one is open.

```sql
-- WRONG: silently does nothing
dataview dvOrder (datasource: microflow Mod.DS_Order, onclick: show page Mod.Detail) {
  dynamictext t (content: 'Open')
}

-- RIGHT: the container carries the click
dataview dvOrder (datasource: microflow Mod.DS_Order) {
  container clickable (onclick: show page Mod.Detail) {
    dynamictext t (content: 'Open')
  }
}
```

Pluggable widgets are exempt: their action slots come from the widget's own
definition and are routed by the widget engine, so `datagrid` (DataGrid 2) and
`pluggablewidget '…' (onclick: …)` are written normally.

### CONTAINER / CUSTOMCONTAINER Widgets

Generic container for grouping widgets. `customcontainer` is an alias for `container` (both map to `Forms$DivContainer`):

```sql
-- Basic container with CSS class
container card1 (class: 'card', style: 'padding: 16px;') {
  dynamictext title (content: 'Card Title', rendermode: H4)
  dynamictext body (content: 'Card body content')
}

-- Container with design properties
container spaced1 (designproperties: ('Spacing top': 'Large', 'Full width': on)) {
  dynamictext text1 (content: 'Spaced full-width content')
}

-- Nested containers with combined styling
customcontainer outer1 (class: 'section') {
  container inner1 (class: 'card', designproperties: ('Spacing top': 'Medium')) {
    dynamictext text1 (content: 'Nested content')
  }
}
```

**Clickable container (On click action).** A container can trigger an action when
clicked — use `OnClick:` (or the equivalent `Action:` keyword) with any client
action (`microflow`, `nanoflow`, `show page`, `save changes`, …):

```sql
container card1 (OnClick: call microflow MyModule.ACT_OpenDetails, class: 'clickable-card') {
  dynamictext title (content: 'Open details')
}
```

This maps to the Mendix Container's **On click** event (`Forms$DivContainer.OnClickAction`).
A container with no `OnClick:`/`Action:` is non-clickable (a no-op action), exactly as in Studio Pro.

**Prefer a clickable container over an `actionbutton` when the trigger needs child
widgets or a context argument.** An `actionbutton` can't contain child widgets and
maps only page-context object parameters — so a tile showing a digit over a label,
or a card that opens a specific object, is best built as a `container` with
`OnClick:`. The container's `OnClick:` takes the same `(Param: …)` argument syntax
as an `actionbutton`'s `action:`:

```sql
-- Rich, parameterised trigger: a card that opens the object it represents
container tileCard (OnClick: call microflow MyModule.ACT_Open(Item = $currentObject), class: 'tile') {
  dynamictext tileValue (content: '4')
  dynamictext tileLabel (content: '4 LEFT', class: 'tile-label')
}
```

Note the Mendix limit this works around: a button (or `OnClick`) can map **object**
parameters from the page context but **cannot pass a literal argument**. To vary a
literal per trigger (e.g. a 1–9 number pad), make one real microflow and a thin
wrapper per value (`ACT_Set1`…`ACT_Set9`), each calling the shared implementation.

### FOOTER Widget

Container for form action buttons. Inside a data view it is the data view's
footer region, which stores no name — write `footer { … }` and address it as
`dvName.footer` in `alter page`:

```sql
footer {
  actionbutton btnSave (caption: 'Save', action: save changes, buttonstyle: primary)
  actionbutton btnCancel (caption: 'Cancel', action: cancel changes)
}
```

### HEADER Widget

Container for header content:

```sql
header headerName {
  dynamictext title (content: 'Form Title', rendermode: H3)
}
```

### CONTROLBAR Widget

Control bar for data widgets:

```sql
controlbar {
  actionbutton btnNew (caption: 'New', action: create object Module.Entity then show page Module.EditPage, buttonstyle: primary)
}
```

**A control bar is not row-scoped.** It sits above the rows, so the grid's
current object is not in scope there — an action calling a flow with a parameter
gets **CE1571** unless you give it an argument, and `$currentObject` is unbound
(`mxcli check` reports MDL-BUTTON01). The exception is a grid nested inside a
data view or list view item: there `$currentObject` is the *enclosing* object,
not a grid row, and it builds clean. The remedy is the grid's **selection**,
addressed by the widget's own name and available once `selection:` is set:

```sql
datagrid dgMaterials (
  datasource: database from Module.Material,
  selection: single
) {
  column (attribute: Name, caption: 'Name')

  -- Row-scoped: the grid's row supplies the parameter, no argument needed.
  column (caption: 'Row') {
    container cRowUnlink (action: call nanoflow Module.ACT_UnLink, class: 'command') {
      actionbutton btnRowUnlink (caption: 'Unlink')
    }
  }

  controlbar {
    -- Not row-scoped: pass the selection explicitly.
    container cUnlink (
      class: 'command',
      action: call nanoflow Module.ACT_UnLink (Material = $dgMaterials)
    ) {
      actionbutton btnUnlink (caption: 'Unlink')
    }
  }
}
```

A **container** takes an argument list exactly like an `actionbutton` does — the
two share one action grammar. Reaching for a button because a container "cannot
pass parameters" changes the rendering for no reason (mendixlabs/mxcli#1082).

**A data container's name is a variable only *below* it.** `$dvOrder` reads data
view `dvOrder`'s object from a data view, list or grid nested inside it. In the
container's own context — directly inside it, through plain containers, or in the
control bar of a grid inside it — the object is `$currentObject`, and reading
`$dvOrder` in an expression there (`$dvOrder/Total`) is **CE0117** "Error(s) in
expression." (`mxcli check` reports MDL-BUTTON02). That holds for every
expression evaluated there: an action argument such as `$dvOrder/Total`,
`Visible:`, `Editable:` and `DynamicClasses:` (CE0117), and a nested list's
XPath `where` (**CE0161**). The same goes for a list view, gallery or grid read
by its own name from its item or row (mendixlabs/mxcli#1324).

Passing the bare name as an action or data-source argument, `Order = $dvOrder`,
is fine: it is stored as a variable reference, not expression text, and builds
clean (measured on 11.12.6 and 11.14.0, ako/mxcli#2149). A grid's own name is
also valid from its control bar — that is the selection, above.

### Charts (Charts.mpk — ColumnChart / BarChart / AreaChart / PieChart)

Charts are pluggable widgets whose data lives in one or more `series` object-list
items. Each series binds a datasource (an OQL **view entity** is the natural feed —
one row per category) and picks X/Y attributes on that datasource. Requires the
Charts widget installed (`widgets/Charts.mpk`); run `mxcli widget init -p app.mpr`.

```sql
mdl 1;
-- Aggregated view entity = the chart's data source
create view entity Sales.ByRegion (Region: string(100), Total: decimal) as
  select s.Region as Region, sum(s.Amount) as Total
  from Sales.Sale as s group by s.Region;

create page Sales.Dashboard (Title: 'Revenue', Layout: Atlas_Core.Atlas_Default) {
  pluggablewidget 'com.mendix.widget.web.columnchart.ColumnChart' revenueChart {
    series sRevenue (
      dataSet: static,
      DataSource: database from Sales.ByRegion,   -- or: staticDataSource: database from Sales.ByRegion
      staticXAttribute: Region,
      staticYAttribute: Total,
      staticName: 'Revenue'
    )
  }
};
```

Notes:
- `DataSource:` inside a series is a friendly alias for `staticDataSource:` /
  `dynamicDataSource:` (chosen by `dataSet`); either form works.
- X/Y attributes resolve against the **series' own** datasource entity, not the page.
- Add multiple `series ( ... )` blocks for multi-series charts. BarChart/AreaChart/
  PieChart use the same `series` shape.
- **CE0463 at `mx check`**: charts can report "widget definition changed" from
  widget-version drift (embedded template vs the installed `Charts.mpk`), even for a
  chart with no series. Clear it with **`mxcli fix widgets -p app.mpr`**, which applies
  the widget normalization to the project and keeps your storage format.
  `mxcli docker check` checks the stored project and labels each such CE0463
  `stale widget definition — mxcli fix widgets fixes it`; a CE0463 labelled
  `persists after update-widgets` is not drift, and `fix widgets` will not clear it.
  `docker build` and `docker check --update-widgets` normalize only a **temporary
  copy**, so they pass while the stored project still fails MxBuild and
  `mxcli run --local` with CE0463.
  **Do NOT run bare `mx update-widgets` on an MPRv2 project** (one with an
  `mprcontents/` folder — everything `mxcli new` creates). `mx update-widgets` rewrites
  the project into the single-file v1 format and **deletes `mprcontents/`**, which
  corrupts a git working tree, breaks a running `mxcli run --local` loop, and can leave
  Studio Pro unable to open the project. `mxcli fix widgets` restores the v2 storage
  around the normalization, so it is safe; raw
  `mx update-widgets` is only safe on a v1 project (or on a throwaway copy used purely
  for diagnosis).
- LineChart/BubbleChart/HeatMap/TimeSeries are **also MDL-authorable** (via the
  `line`/`scalecolor` object-lists) — see
  `mdl-examples/doctype-tests/34-chart-widget-examples.mdl` for working examples.
  (They author on the modelsdk engine.)
- **Slider / RangeSlider**: set `showTooltip: false`. The tooltip calls React's
  removed `findDOMNode` on Mendix 11, throwing "Could not render widget" on drag — a
  runtime crash `mx check` cannot catch (only a running build does). See
  `atlas-design` for the full runtime-verification rule.
