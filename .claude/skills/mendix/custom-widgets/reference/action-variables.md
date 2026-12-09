# Action variables

Supporting reference for [custom-widgets](../SKILL.md).

An action slot may offer **action variables**: values the widget hands the flow it
calls. The Combobox's `onChangeFilterInputEvent` offers `filterInput`, the text
typed into its filter. `mxcli widget describe <name>` prints
`offers $<widget>.<key>` on such a slot.

Pass one to a flow parameter as `$widget.key`, or as `$widget` alone when the slot
offers exactly one:

```sql
mdl 1;
alter page M.Thing_Edit {
  set ('onChangeFilterInputEvent': call microflow M.OCH_Filter(Filter = $cbKind.filterInput)) on cbKind;
};
```

- It is stored as the widget plus the key (`PageVariable.SubKey`); describe prints
  it back as `$widget.key`.
- `$widget` used to be read as the widget's *selection* there, with an empty
  SubKey: `check` and `exec` were clean and mx check reported CE0115
  (ako/mxcli#2923).
- A key the slot does not offer is refused, naming the keys it does; mx checks the
  key too (CE0115).
- An object-list item slot's variables are not bound yet (unmeasured).
