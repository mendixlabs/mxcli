# CONV017: Calculated attributes
#
# Mendix runs a calculated attribute's microflow for every object it retrieves
# ("Each time an object with a calculated attribute is retrieved, the
# attribute is calculated", docs.mendix.com/refguide/attributes), and the value
# can be neither sorted nor filtered on. The cost depends on what the
# microflow does (ako/mxcli#2779):
#
#   - one that retrieves (over an association or from the database), itself
#     or in a microflow it calls, runs a query per object retrieved: a page
#     listing 50 objects runs 50. Reported as a warning. A view entity can
#     compute the value in the same query (an OQL aggregate), or a stored
#     attribute can be kept up to date by the data it derives from;
#   - one that only derives the value from the object's own attributes is
#     cheap per object, but still runs on every retrieve and cannot be sorted
#     or filtered. Reported as info: store it (before-commit) or compute it in
#     a view entity.
#
# A view entity is suggested only on Mendix 10.18 and later, where they exist.

RULE_ID = "CONV017"
RULE_NAME = "NoCalculatedAttributes"
DESCRIPTION = "Calculated attributes run a microflow for every object retrieved; one that queries the database is a query per object"
CATEGORY = "performance"
SEVERITY = "info"

def _version_at_least(version, major, minor):
    parts = version.split(".")
    if len(parts) < 2 or not parts[0].isdigit() or not parts[1].isdigit():
        return False
    v = (int(parts[0]), int(parts[1]))
    return v[0] > major or (v[0] == major and v[1] >= minor)

def _first_retrieve(microflow, max_depth):
    """The retrieve a microflow or one it calls (to max_depth) performs: a
    (microflow, what it retrieves) pair, or None."""
    seen = {}
    queue = [(microflow, 0)]
    for _ in range(200):
        if not queue:
            return None
        mf, depth = queue.pop(0)
        if mf in seen:
            continue
        seen[mf] = True
        for r in refs_from(mf):
            if r.ref_kind == "retrieve":
                if r.target_type == "ASSOCIATION":
                    return (mf, "over " + r.target_name)
                return (mf, r.target_name + " from the database")
        if depth < max_depth:
            for r in refs_from(mf):
                if r.ref_kind == "call" and r.target_type == "MICROFLOW" and r.target_name not in seen:
                    queue.append((r.target_name, depth + 1))
    return None

def _shown_on(attribute):
    docs = {}
    for r in refs_to(attribute):
        if r.ref_kind == "member" and r.source_type in ("PAGE", "SNIPPET"):
            docs[r.source_name] = True
    return sorted(docs.keys())

def check():
    violations = []
    view_entities = _version_at_least(mendix_version(), 10, 18)

    for entity in entities():
        if entity.is_external:
            continue

        for attr in attributes_for(entity.qualified_name):
            if not attr.is_calculated:
                continue
            qn = entity.qualified_name + "." + attr.name
            mf = attr.calculated_microflow
            shown = _shown_on(qn)
            where = ""
            if shown:
                where = " It is shown on {}, where every object displayed runs it.".format(", ".join(shown))
            loc = location(
                module=entity.module_name,
                document_type="Entity",
                document_name=entity.qualified_name,
            )

            retrieve = None
            if mf:
                retrieve = _first_retrieve(mf, 3)

            if retrieve:
                via = ""
                if retrieve[0] != mf:
                    via = " (in {}, which it calls)".format(retrieve[0])
                alternative = "Keep it in a stored attribute that the data it reads updates on commit"
                if view_entities:
                    alternative = "Compute it in a view entity instead (an OQL aggregate joins it into the same query), or keep it in a stored attribute that the data it reads updates on commit"
                violations.append(violation(
                    message="Attribute '{}' is calculated by {}, which retrieves {}{}: a database query for every {} retrieved.{}".format(
                        qn, mf, retrieve[1], via, entity.name, where),
                    location=loc,
                    severity="warning",
                    suggestion=alternative + ". A calculated attribute also cannot be sorted or filtered on.",
                ))
                continue

            alternative = "Store it, set by a before-commit event handler"
            if view_entities:
                alternative = "Store it, set by a before-commit event handler, or compute it as a column of a view entity"
            by = ""
            if mf:
                by = " by " + mf
            violations.append(violation(
                message="Attribute '{}' is calculated{}, which runs for every {} retrieved, and cannot be sorted or filtered on.{}".format(
                    qn, by, entity.name, where),
                location=loc,
                suggestion=alternative + ".",
            ))

    return violations
