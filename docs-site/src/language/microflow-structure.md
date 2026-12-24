# Structure

This page covers the structural elements of a microflow definition: the `CREATE MICROFLOW` syntax, parameters, variable declarations, return values, and annotations.

## Full CREATE MICROFLOW Syntax

```sql
CREATE [OR REPLACE] MICROFLOW <Module.Name>
  [FOLDER '<path>']
BEGIN
  [<declarations>]
  [<activities>]
  [RETURN <value>;]
END;
```

The `OR REPLACE` modifier overwrites an existing microflow of the same name. The `FOLDER` clause organizes the microflow within the module's folder structure.

## Parameters

Parameters are declared with `DECLARE` at the top of the `BEGIN...END` block. They define the inputs to the microflow.

### Primitive Parameters

```sql
DECLARE $Name String;
DECLARE $Count Integer;
DECLARE $IsActive Boolean;
DECLARE $Amount Decimal;
DECLARE $StartDate DateTime;
```

Supported primitive types: `String`, `Integer`, `Long`, `Boolean`, `Decimal`, `DateTime`.

### Entity Parameters

Entity parameters receive a single object:

```sql
DECLARE $Customer MyModule.Customer;
```

> **Important:** Do not use `= empty` or `AS` with entity declarations. The correct syntax is simply `DECLARE $Var Module.Entity;`.

### List Parameters

List parameters receive a list of objects:

```sql
DECLARE $Orders List of Sales.Order = empty;
```

The `= empty` initializer creates an empty list. This is required for list declarations.

### Parameter vs. Local Variable

In MDL, all `DECLARE` statements at the top of a microflow are treated as parameters. Variables created by activities (such as `$Var = CREATE ...` or `RETRIEVE $Var ...`) are local variables. If you need a local variable with a default value, use `DECLARE` followed by `SET`:

```sql
DECLARE $Counter Integer = 0;
SET $Counter = 10;
```

## Variables and Assignment

### Variable Declaration

```sql
DECLARE $Message String = 'Hello';
DECLARE $Total Decimal = 0;
DECLARE $Found Boolean = false;
```

### Assignment with SET

Change the value of an already-declared variable:

```sql
SET $Counter = $Counter + 1;
SET $FullName = $FirstName + ' ' + $LastName;
SET $IsValid = $Amount > 0;
```

The variable must be declared before it can be assigned.

### Variables from Activities

Activities like CREATE and RETRIEVE produce result variables:

```sql
$Order = CREATE Sales.Order (Status = 'New');
RETRIEVE $Customer FROM Sales.Customer WHERE Email = $Email FIRST;
$Result = CALL MICROFLOW Sales.CalculateTotal (Order = $Order);
```

## Return Values

Every flow path should end with a `RETURN` statement. The return type is inferred from the returned value.

### Returning a Primitive

```sql
RETURN true;
RETURN $Total;
RETURN 'Success';
```

### Returning an Object

```sql
RETURN $Order;
```

### Returning a List

```sql
RETURN $FilteredOrders;
```

### Returning an Enumeration

Declare the type in the signature with `returns enum Module.Name`; `returns Enumeration(Module.Name)` is the same. A bare `returns Module.Name` is also accepted when no entity has that name and an enumeration does. If an entity and an enumeration share the name, the entity wins, so write `enum` when a name could be either. Nanoflows and rules take the same spellings, and a rule must return a Boolean or an enumeration.

```sql
CREATE MICROFLOW Shop.SUB_Pick () RETURNS enum Shop.Variant AS $Variant
BEGIN
  RETURN Shop.Variant.Original;
END;
```

### Returning Nothing

If the microflow returns nothing (void), you can omit the `RETURN` or use:

```sql
RETURN;
```

## Annotations

Annotations are metadata decorators placed **before** an activity. They control visual layout and documentation in Mendix Studio Pro.

### Position

Set the canvas position of the next activity:

```sql
@position(200, 100)
$Order = CREATE Sales.Order (Status = 'New');
```

Positions are optional. A microflow written without them is laid out by mxcli: the
main line runs left to right and wraps onto a new row once it passes two canvas
widths (2880 px); a guard — `if … then …; return; end if` — drops its branch into the
lane below while the main line carries on above it; a custom error handler's row hangs
in that same lane, 130 px under its activity; and a `case` of four or more branches
leaves the decision in three groups (top, right, bottom) so its lines do not cross.
Whatever reaches down into the lane — a decision, a loop, an activity with an error
handler of its own — waits for the lane to clear, so two consecutive handlers never
share a row; a plain activity does not wait. A statement that carries `@position` is
never moved, and becomes the start of the row for the statements after it; the
statements before it keep the places the builder derives for them, and only a
`@position` on the first statement moves the start event. So either place everything
or nothing: a few hand-placed statements are not measured against what is laid out
around them.

That is the default style. A project can choose another — the ELSE branch as a
column under its decision, a guard's early return kept on the line, no wrapping —
in a committed `layout-config.yaml`; flows written without `@position` then follow
it. See [Choosing a layout style](../tools/flow-layout.md#choosing-a-layout-style).

To re-arrange a flow that already exists — one drawn in Studio Pro, or one whose
positions no longer fit after edits — run `mxcli layout flows`. It applies this
same layout to the stored flow and changes nothing but coordinates; see
[Microflow and Nanoflow Layout](../tools/flow-layout.md).

### Start event

The start event has no statement of its own, so `@start` goes on the **first**
statement — the one the start flows into:

```sql
@start(145, 200)
@position(260, 200)
$Order = CREATE Sales.Order (Status = 'New');
```

It is optional. Omitted, the start is placed one spacing unit left of the first
activity on that activity's centre line, and a rewrite re-derives it so the start
follows the activities when they move. A start that is *not* at that derived spot
was placed on purpose — in Studio Pro or with `@start` — so it survives a rewrite
that does not mention it, and `DESCRIBE` emits an `@start` line for it. An
explicit `@start` overrides both.

### Anchors

`@anchor(from: X, to: Y)` picks the side (`top`, `right`, `bottom`, `left`) each
end of a flow attaches to: `to` is the flow arriving at the statement, `from` the
flow leaving it. On an `if`, `true: (from: …, to: …)` and `false: (…)` are its
branches, and `from` is the flow leaving its closing merge — the merge has no
statement of its own, just as its position rides on the `if` as `@merge`:

```sql
create microflow Sales.ACT_CheckFactory ($Factory: Sales.Factory)
begin
  @anchor(from: bottom, to: top)
  @merge(2650, 200)
  if $Factory/Latitude = empty then
    log warning node 'Factory' 'No location';
  end if;
end;
```

This is how `DESCRIBE` writes a decision whose merge drops onto the next row.

A branch's last flow enters the closing merge too, and that end has no statement
either: `true: (merge: left)` (or `B: (merge: bottom)` on a `case` outcome) is
the side it enters by. `DESCRIBE` writes it only when the builder would choose
another side — a copy made from the description keeps the edge where it was
drawn (ako/mxcli#2851).

An annotation never reaches the far end of its own outgoing flow: that end is
the next statement's `to:`. A straight vertical edge from A down to B is
`@anchor(from: bottom)` on A **and** `@anchor(to: top)` on B.

A `case` names each outcome's edge by its `when` value, `(empty)` included, and
its own `from:` is the flow leaving its merge, as on an `if`:

```sql
create microflow Sales.ACT_RouteOrder ($Order: Sales.Order)
begin
  @anchor(Open: (from: right), (empty): (from: bottom, to: top))
  case $Order/Status
    when Open then
      log info node 'Order' 'open';
    when Closed then
      log info node 'Order' 'closed';
    when (empty) then
      log warning node 'Order' 'no status';
  end case;
end;
```

An outcome not named keeps its default side (with up to three outcomes: the
first leaves the top corner, the second the right, the third the bottom).
`DESCRIBE` writes an outcome only where its stored side differs from that.

### Layout in `DESCRIBE` output

`DESCRIBE MICROFLOW` and `DESCRIBE NANOFLOW` print a layout annotation —
`@position`, `@merge`, `@anchor`, `@curve`, `@start` — only where the layout
would not produce it on its own. A flow written without annotations describes
without them. A statement placed by hand keeps its `@position`, and the
statements the layout places after it follow from it without one.

A line Studio Pro draws with right angles (an orthogonal line, Mendix 10.16 and
later) describes as `@curve(orthogonal)`, or `@curve(orthogonal: (525, 281))`
when segments of it were dragged, and `create` writes it back as an orthogonal
line. The flows out of the start event and out of a merge have no statement to
carry the annotation, so they are drawn orthogonally when the flows around them
are.

`DESCRIBE MICROFLOW … WITH LAYOUT` (and `DESCRIBE NANOFLOW … WITH LAYOUT`)
states the whole layout instead: `@start`, every `@position`, and an `@anchor`
with both sides on every connected activity and decision, also where they equal
what the layout would produce. It is for tools that read the description back
into a layout model, where "not stated" and "default" must differ. The output
executes like any description, and `CREATE OR MODIFY` with it leaves the flow
unchanged.

Sizes are written the same way. A loop whose box is not the one the layout
would compute prints `@size(w, h)`, as does a `while true` loop-head merge or a
`merge <label>` that is not 40×40, and a decision's closing merge of another
size prints it as `@merge(x, y, w, h)`. Studio Pro draws merges at 90×60, so a
flow from Studio Pro keeps its boxes when it is dropped and created again.

An activity or a decision resized in Studio Pro prints `@size(w, h)` too —
anything other than 120×60 for an activity or a `split type`, or 90×60 for a
decision — and the
same annotation gives a generated one its size. `CREATE OR MODIFY` resizes the
stored box when the script states another `@size`; a statement without one
keeps the box it is stored with, as one without `@position` keeps its place.

Whether an annotation is needed is not guessed from the coordinates. `DESCRIBE`
builds the flow again from its own output, exactly as `CREATE OR MODIFY` would
(nothing is written), and every node that lands elsewhere keeps its annotation.
So re-executing a description never moves a node: a flow drawn in Studio Pro
comes back with its layout, because Studio Pro positions are not ones the layout
produces. `DESCRIBE … WITH HANDLES` and `DESCRIBE … NORMALIZED` still print every
annotation.

### Caption

Set a custom caption displayed on the activity in the canvas:

```sql
@caption 'Create new order'
$Order = CREATE Sales.Order (Status = 'New');
```

### Color

Set the background color of the activity:

```sql
@color Green
COMMIT $Order;
```

### Annotation (Visual Note)

Attach a visual annotation note to the next activity:

```sql
@annotation 'This step validates the input before saving'
VALIDATION FEEDBACK $Customer/Email MESSAGE 'Email is required';
```

A note is a node of its own, so one note can document several activities. Give it
an `id:` at its first mention and refer to that id afterwards; without the id, two
notes with the same text stay two notes:

```sql
@annotation(id: n1, text: 'Both of these touch the same record')
COMMIT $Order;
@annotation(id: n1)
COMMIT $Invoice;
```

The id is scoped to the statement being written and is not stored in the model:
`DESCRIBE` numbers shared notes afresh every time.

### A Note Attached to Nothing

A note on the canvas that documents the flow rather than one activity is written
on the first statement with `free: true`; `DESCRIBE` writes every such note that
way:

```sql
@annotation(text: 'Purpose: route incoming orders', position: (500, 0), free: true)
log info node 'Order' 'start';
```

Without `free:`, a note written before the statement's `@position`, `@caption`,
`@color` or `@anchor` is free and one written after them (or with none) is
attached. `free: false` attaches it whatever follows (ako/mxcli#2826).

### Linking a Note to the Start Event or to Another Note

Studio Pro also draws a line from a note to the **start event**, or from one note to
**another note**. Neither end has a statement to write an `@annotation` on, so the
note at the line's start says where it goes, with `link:`:

```sql
@annotation(text: 'Runs nightly', position: (80, 300), link: start)
@annotation(id: n1, text: 'Validates the order')
@annotation(text: 'See the note on validation', position: (100, -40), link: n1)
VALIDATION FEEDBACK $Order/Total MESSAGE 'Required';
```

`link: start` is the start event; `link: n1` is the note declared `id: n1` anywhere in
the flow, before or after the line. `link:` is repeatable. `DESCRIBE` prints both, so
a round trip keeps the lines and their direction. An `ALTER` fragment has no start
event of its own, so `link: start` is refused there.

### Attaching a Note Already in the Flow

`ALTER MICROFLOW` (and `ALTER NANOFLOW`) inserts or replaces a fragment of a stored
flow. The fragment cannot see the `id:` labels `DESCRIBE` prints, so it names a note
that is already in the flow by its **text**, with `existing:`:

```sql
ALTER MICROFLOW Sales.ACT_ProcessOrder {
  INSERT AFTER LOG NODE 'Sales' 'validated' BEGIN
    @annotation(existing: 'Validates the order')
    LOG INFO NODE 'Sales' 'discount applied';
  END;
};
```

The new activity is joined to the stored note, which keeps its identity, text and
place on the canvas. The text must match exactly one note of the flow, as `DESCRIBE`
prints it; when no note matches, or several do, the statement is refused and the
message lists the flow's notes. `existing:` never creates a note and takes no other
parameter, and only an `ALTER` fragment accepts it — a `CREATE` states the whole
flow and declares its notes.

### Combining Annotations

Multiple annotations can be stacked before a single activity:

```sql
@position(300, 200)
@caption 'Validate and save'
@color Green
@annotation 'Final step: commit the validated order'
COMMIT $Order;
```

## Complete Example

```sql
CREATE MICROFLOW Sales.ACT_ProcessOrder
FOLDER 'Orders/Processing'
BEGIN
  -- Parameters
  DECLARE $Order Sales.Order;
  DECLARE $ApplyDiscount Boolean;

  -- Local variable
  DECLARE $Total Decimal = 0;

  -- Retrieve order lines
  RETRIEVE $Lines FROM $Order/Sales.OrderLine_Order;

  -- Calculate total
  @caption 'Calculate total'
  $Total = CALL MICROFLOW Sales.SUB_CalculateTotal (
    OrderLines = $Lines
  );

  -- Apply discount if requested
  IF $ApplyDiscount THEN
    SET $Total = $Total * 0.9;
  END IF;

  -- Update order
  CHANGE $Order (
    TotalAmount = $Total,
    Status = 'Processed'
  );
  COMMIT $Order;

  RETURN $Order;
END;
```
