# DESIGN002: Literal colour in an inline style
#
# A colour written into a widget's, page's or layout's inline style is fixed:
# it does not follow the theme's palette, a re-theme, or dark mode. It is right
# under the one theme it was picked for and wrong under every other — a light
# text colour stays light on a dark ground. Use a theme token, var(--…), or a
# class the theme styles.
#
# Flagged: #hex, rgb()/rgba()/hsl()/hsla()/hwb()/lab()/lch()/oklab()/oklch()/
# color(), and CSS named colours, in a colour-bearing property. Not flagged:
# var(--token) (a fallback inside var() is the token's default, not a literal),
# transparent, currentColor, inherit, initial, unset, and properties that hold
# no colour. url(...) is skipped, so an image named red.png is not "red".
#
# Part of the UI quality work (ako/mxcli#2808).

RULE_ID = "DESIGN002"
RULE_NAME = "InlineLiteralColour"
DESCRIPTION = "A literal colour in an inline style ignores the theme's palette and dark mode"
CATEGORY = "design"
SEVERITY = "info"

COLOUR_PROPS = {
    "background": True, "border": True, "border-top": True, "border-right": True,
    "border-bottom": True, "border-left": True, "border-block": True, "border-inline": True,
    "outline": True, "box-shadow": True, "text-shadow": True, "fill": True, "stroke": True,
    "column-rule": True, "text-decoration": True,
    # gradients: their stops are colours
    "background-image": True, "border-image": True,
}

NAMED = {n: True for n in """
aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue
blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk
crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki
darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen
darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue
dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite
gold goldenrod gray green greenyellow grey honeydew hotpink indianred indigo ivory khaki
lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral lightcyan
lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen
lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen
magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen
mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream
mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid
palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink plum
powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown
seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen
steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow
yellowgreen
""".split()}

def is_colour_prop(prop):
    return "color" in prop or prop in COLOUR_PROPS

def strip_vars(value):
    """value with every var(...) and url(...) removed, nested parentheses
    included: a var() fallback is the token's default, and an image file
    named red.png is not the colour red."""
    out = ""
    depth = 0  # parenthesis depth inside a var(), 0 outside
    skip_until = -1
    for i in range(len(value)):
        if i < skip_until:
            continue
        if depth == 0 and value[i:i + 4].lower() in ("var(", "url("):
            depth = 1
            skip_until = i + 4
            continue
        if depth > 0:
            c = value[i]
            if c == "(":
                depth += 1
            elif c == ")":
                depth -= 1
            continue
        out += value[i]
    return out

def literals(value):
    v = strip_vars(value)
    found = []
    found += find_all(v, r"#[0-9a-fA-F]{3,8}\b")
    found += find_all(v, r"(?i)\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\([^)]*\)")
    for word in find_all(v, r"[A-Za-z]+"):
        if word.lower() in NAMED:
            found.append(word)
    return found

def literal_declarations(style):
    out = []
    for decl in style.split(";"):
        if ":" not in decl:
            continue
        prop, value = decl.split(":", 1)
        prop = prop.strip().lower()
        if not is_colour_prop(prop):
            continue
        lits = literals(value)
        if lits:
            out.append("{}: {}".format(prop, ", ".join(lits)))
    return out

SUGGESTION = ("Use a theme token, e.g. var(--brand-primary), or a class the theme styles, " +
              "so the colour follows the palette and dark mode.")

def check():
    out = []
    for p in pages():
        decls = literal_declarations(p.style)
        if decls:
            out.append(violation(
                message="Page {} has a literal colour in its style: {}".format(p.qualified_name, "; ".join(decls)),
                location=location(module=p.module_name, document_type="page", document_name=p.name, document_id=p.id),
                suggestion=SUGGESTION,
            ))
    for l in layouts():
        decls = literal_declarations(l.style)
        if decls:
            out.append(violation(
                message="Layout {} has a literal colour in its style: {}".format(l.qualified_name, "; ".join(decls)),
                location=location(module=l.module_name, document_type="layout", document_name=l.name, document_id=l.id),
                suggestion=SUGGESTION,
            ))
    for w in widgets():
        decls = literal_declarations(w.style)
        if decls:
            out.append(violation(
                message="Widget {} on {} has a literal colour in its style: {}".format(w.name, w.container_qualified_name, "; ".join(decls)),
                location=location(
                    module=w.module_name,
                    document_type=w.container_type.lower() if w.container_type else "page",
                    document_name=w.container_qualified_name,
                ),
                suggestion=SUGGESTION,
            ))
    return out
