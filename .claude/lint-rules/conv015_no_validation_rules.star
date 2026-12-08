# CONV015: Validation Rules Belong in Both Places
#
# Validation has two layers, and both are intended:
#
#   - Entity validation rules protect the DATA. They run on every commit, through
#     every path — pages, other microflows, REST/OData, import mappings, Java
#     actions — and `unique` is the only check that holds when two sessions save
#     at the same time: a microflow that retrieves "is there one already?" and
#     then commits races. Unique and required rules therefore stay on the entity;
#     they are what ARCH003's business key consists of.
#   - VAL_ microflows serve the USER: feedback next to the field, messages that
#     explain the context, checks across fields and objects.
#
# This rule leaves unique and required rules alone (ako/mxcli#2931: flagging them
# meant an entity satisfying ARCH003 always raised CONV015). It notes the other
# rule kinds — regex, range, max length, equals — at info level: their message is
# fixed and context-free, which a VAL_ microflow usually expresses better.

RULE_ID = "CONV015"
RULE_NAME = "ValidateInBothPlaces"
DESCRIPTION = "Keep unique and required rules on the entity; prefer VAL_ microflows for other validation rules"
CATEGORY = "quality"
SEVERITY = "info"

def data_quality_rules(entity):
    """The unique and required rules on the entity's attributes."""
    n = 0
    for attr in attributes_for(entity.qualified_name):
        if attr.is_unique:
            n += 1
        if attr.is_required:
            n += 1
    return n

def check():
    violations = []

    for entity in entities():
        if entity.entity_type != "Persistent" or entity.is_external:
            continue
        if entity.validation_rule_count == 0:
            continue

        other = entity.validation_rule_count - data_quality_rules(entity)
        if other <= 0:
            continue

        violations.append(violation(
            message="Entity '{}' has {} validation rule(s) other than unique or required. Their message cannot explain the context; a VAL_ microflow usually can.".format(
                entity.qualified_name, other
            ),
            location=location(
                module=entity.module_name,
                document_type="Entity",
                document_name=entity.qualified_name,
            ),
            suggestion="Check these in a VAL_{} microflow for feedback next to the field. Keep unique and required rules on the entity: they guard every commit path.".format(entity.name),
        ))

    return violations
