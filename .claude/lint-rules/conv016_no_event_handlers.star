# CONV016: No Entity Event Handlers
#
# Event handlers on entities (before/after commit, create, delete, rollback)
# execute implicitly and can cause hard-to-debug side effects. Use explicit
# microflow calls (BCO_, ACO_, BCR_, ACR_, BDE_, ADE_) instead.
#
# Graded (ako/mxcli#2784):
#
#   - a handler that commits, changes or deletes objects of ANOTHER entity —
#     itself or in a microflow it calls (to depth 3) — widens what a commit
#     stores: committing one object silently writes others, and nothing at the
#     commit shows it. Reported as a warning, naming what it touches;
#   - a handler that only works on its own object (sets its attributes,
#     validates it) is reported as info, as before.
#
# "Another entity" leaves out the entity's own generalizations: a handler
# changing its object through a parameter typed as the generalization touches
# the same object.

RULE_ID = "CONV016"
RULE_NAME = "NoEventHandlers"
DESCRIPTION = "Avoid entity event handlers; use explicit microflow calls instead. A handler that writes other entities is a warning"
CATEGORY = "performance"
SEVERITY = "info"

_VERBS = {"commit": "commits", "change": "changes", "delete": "deletes"}

def _writes(microflow, own, max_depth):
    """What a handler microflow, or one it calls (to max_depth), writes of
    entities outside `own`: a sorted list of "<verb> <entity>[ (in <mf>)]"."""
    found = {}
    seen = {}
    queue = [(microflow, 0)]
    for _ in range(200):
        if not queue:
            break
        mf, depth = queue.pop(0)
        if mf in seen:
            continue
        seen[mf] = True
        refs = refs_from(mf)
        for r in refs:
            verb = _VERBS.get(r.ref_kind)
            if verb == None or r.target_type != "ENTITY" or r.target_name in own:
                continue
            where = ""
            if mf != microflow:
                where = " (in {})".format(mf)
            found["{} {}{}".format(verb, r.target_name, where)] = True
        if depth < max_depth:
            for r in refs:
                if r.ref_kind == "call" and r.target_type == "MICROFLOW" and r.target_name not in seen:
                    queue.append((r.target_name, depth + 1))
    return sorted(found.keys())

def check():
    violations = []

    parent = {}
    for e in entities():
        if e.generalization:
            parent[e.qualified_name] = e.generalization

    handlers = {}
    for h in entity_event_handlers():
        handlers.setdefault(h.entity, []).append(h)

    for entity in entities():
        if entity.entity_type != "Persistent" or entity.is_external:
            continue

        if not entity.has_event_handlers:
            continue

        loc = location(
            module=entity.module_name,
            document_type="Entity",
            document_name=entity.qualified_name,
        )

        own = {}
        cur = entity.qualified_name
        for _ in range(20):
            if not cur or cur in own:
                break
            own[cur] = True
            cur = parent.get(cur, "")

        wide = []
        for h in handlers.get(entity.qualified_name, []):
            if not h.microflow:
                continue
            writes = _writes(h.microflow, own, 3)
            if writes:
                wide.append("{} ({} {}) {}".format(
                    h.microflow, h.moment.lower(), h.event.lower(), ", ".join(writes)))

        if wide:
            violations.append(violation(
                message="Entity '{}' has an event handler that writes other entities: {}. A commit of {} then stores more than the object committed, and nothing at the commit shows it.".format(
                    entity.qualified_name, "; ".join(wide), entity.name),
                location=loc,
                severity="warning",
                suggestion="Make the use case's microflow do this explicitly, next to the commit, so what it stores together is visible there",
            ))
            continue

        violations.append(violation(
            message="Entity '{}' has event handlers. Event handlers execute implicitly and can cause hidden side effects.".format(
                entity.qualified_name
            ),
            location=loc,
            suggestion="Replace event handlers with explicit microflow calls (BCO_, ACO_, BCR_, ACR_, BDE_, ADE_ prefixes)",
        ))

    return violations
