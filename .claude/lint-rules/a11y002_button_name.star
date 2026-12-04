# A11Y002: Button or link with no name (WCAG 4.1.2 Name, role, value)
#
# A button's accessible name is its caption, else its tooltip, which the client
# renders as aria-label (measured on Mendix 11.16). Its icon is aria-hidden and
# names nothing. A button with an icon and neither caption nor tooltip — the
# edit and delete buttons in a grid row, typically — is announced as "button"
# and nothing else. Give it a tooltip that says what it does.
#
# The caption and tooltip are read in the project's default language.
# Part of the UI quality work (ako/mxcli#2808).

RULE_ID = "A11Y002"
RULE_NAME = "ButtonName"
DESCRIPTION = "A button or link with no caption and no tooltip has no name for a screen reader (WCAG 4.1.2)"
CATEGORY = "design"
SEVERITY = "warning"

BUTTONS = {
    "Forms$ActionButton": True,
    "Forms$LinkButton": True,
    "Forms$DropDownButton": True,
    "Forms$SidebarToggleButton": True,
}

def check():
    out = []
    for w in widgets():
        if not BUTTONS.get(w.widget_type, False):
            continue
        if w.caption.strip() or w.tooltip.strip():
            continue
        out.append(violation(
            message = "Button {} on {} has no caption and no tooltip (WCAG 4.1.2): a screen reader announces it with no name".format(w.name, w.container_qualified_name),
            location = location(
                module = w.module_name,
                document_type = w.container_type.lower() if w.container_type else "page",
                document_name = w.container_qualified_name,
            ),
            suggestion = "Give it a tooltip that says what it does, e.g. 'Edit account'; the client reads the tooltip out as the button's name.",
        ))
    return out
