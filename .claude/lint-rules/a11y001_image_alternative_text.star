# A11Y001: Image with no alternative text (WCAG 1.1.1 Non-text content)
#
# The Image widget renders an empty alternative text as <img alt="" role="img">
# (measured on Mendix 11.16): the explicit role cancels what alt="" would
# otherwise say, that the image is decorative, so a screen reader announces an
# image with no name. Give it an alternative text that says what the image
# shows or does. A background image and an icon draw no <img> and are not
# checked; the older image viewers are not either, until their rendering is
# measured.
#
# Whether an alternative text is meaningful is not something a rule can tell.
# Part of the UI quality work (ako/mxcli#2808).

RULE_ID = "A11Y001"
RULE_NAME = "ImageAlternativeText"
DESCRIPTION = "An image with no alternative text has no name for a screen reader (WCAG 1.1.1)"
CATEGORY = "design"
SEVERITY = "warning"

# image_source is the Image widget's datasource; only image and imageUrl draw
# an <img>. The catalog leaves it empty for every other widget.
DRAWN = {"image": True, "imageUrl": True}

def check():
    out = []
    for w in widgets():
        if not DRAWN.get(w.image_source, False):
            continue
        if w.alternative_text.strip():
            continue
        out.append(violation(
            message = "Image {} on {} has no alternative text (WCAG 1.1.1): it renders as an image with no name".format(w.name, w.container_qualified_name),
            location = location(
                module = w.module_name,
                document_type = w.container_type.lower() if w.container_type else "page",
                document_name = w.container_qualified_name,
            ),
            suggestion = "Set the image's alternative text to what it shows or does, e.g. 'Company logo' or 'Photo of the product'.",
        ))
    return out
