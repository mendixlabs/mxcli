# A11Y005: Page with no title (WCAG 2.4.2 Page titled)
#
# A page's title is the browser tab's and the history's, and a pop-up's
# heading. With none, the tab shows only the application's name and a pop-up
# opens without saying what it is for.
#
# A title shared with another page is not flagged: WCAG asks that a title
# describe the page, not that it be unique, and the shared titles measured on
# real apps were variants of one page (with and without a logo).
# Part of the UI quality work (ako/mxcli#2808).

RULE_ID = "A11Y005"
RULE_NAME = "PageTitle"
DESCRIPTION = "A page with no title does not say what it is for (WCAG 2.4.2)"
CATEGORY = "design"
SEVERITY = "warning"

def check():
    out = []
    for p in pages():
        if p.title.strip():
            continue
        out.append(violation(
            message = "Page {} has no title (WCAG 2.4.2)".format(p.qualified_name),
            location = location(module = p.module_name, document_type = "page", document_name = p.name, document_id = p.id),
            suggestion = "Give the page a title that says what it is for, e.g. 'Edit order'.",
        ))
    return out
