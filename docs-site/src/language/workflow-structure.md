# Workflow Structure

A workflow definition consists of a context parameter, an optional overview page, and a sequence of activities. Activities execute in order unless control flow elements (decisions, parallel splits, jumps) alter the sequence.

## CREATE WORKFLOW

```sql
CREATE [OR MODIFY] WORKFLOW <Module>.<Name>
  PARAMETER $<Name>: <Module>.<Entity>
  [OVERVIEW PAGE <Module>.<Page>]
  [ON WORKFLOW EVENTS (<type>, ...) MICROFLOW <Module>.<Microflow> [AS '<description>']] ...
  [ON ANY WORKFLOW EVENT MICROFLOW <Module>.<Microflow> [AS '<description>']] ...
BEGIN
  <activities>
END WORKFLOW;
```

| Element | Description |
|---------|-------------|
| `PARAMETER` | The workflow context object, passed when the workflow is started |
| `OVERVIEW PAGE` | Optional page shown in the workflow admin dashboard |
| `ON WORKFLOW EVENTS` | A microflow run for each listed workflow event; repeatable. See [Workflow Event Handlers](#workflow-event-handlers) |
| Activities | A sequence of user tasks, microflow calls, decisions, etc. |

## Full Example

```sql
CREATE WORKFLOW HR.OnboardEmployee
  PARAMETER $Context: HR.OnboardingRequest
  OVERVIEW PAGE HR.OnboardingOverview
BEGIN
  -- Parallel: IT setup and HR paperwork happen simultaneously
  PARALLEL SPLIT
    PATH 1 {
      USER TASK SetupLaptop 'Set up laptop and accounts'
        PAGE HR.IT_SetupPage
        OUTCOMES 'Done' { };
    }
    PATH 2 {
      USER TASK SignDocuments 'Sign employment documents'
        PAGE HR.DocumentSignPage
        OUTCOMES 'Signed' { };
    };

  -- After both paths complete, manager reviews
  DECISION $WorkflowContext/NeedsManagerApproval CAPTION 'Manager approval required?'
    OUTCOMES TRUE -> {
      USER TASK ManagerReview 'Review onboarding'
        PAGE HR.ManagerReviewPage
        OUTCOMES 'Approve' { } 'Reject' {
          CALL MICROFLOW HR.ACT_RejectOnboarding;
          END WORKFLOW;
        };
    } FALSE -> { };

  CALL MICROFLOW HR.ACT_CompleteOnboarding;
END WORKFLOW;
```

## Ad-hoc Sub-Processes

An ad-hoc sub-process (Mendix 11.18, a beta feature switched on in Studio Pro's
preferences) groups flows that run in any order, each when a microflow
activates its first activity, until the completion condition is true. Each
flow is written `PATH n { … }`, as a parallel split's path is; their order
means nothing to Mendix.

```sql
CREATE WORKFLOW Claims.WF_ResolveClaim
  PARAMETER $WorkflowContext: Claims.Claim
BEGIN
  ADHOC SUBPROCESS resolve CAPTION 'Resolve claim'
    COMPLETES WHEN $WorkflowContext/IsResolved
    PATH 1 { CALL MICROFLOW Claims.ACT_RequestPhotos(Claim = $WorkflowContext) AS requestPhotos; }
    PATH 2 {
      CALL MICROFLOW Claims.ACT_CheckPolicy(Claim = $WorkflowContext) AS checkPolicy;
      CALL MICROFLOW Claims.ACT_CloseClaim(Claim = $WorkflowContext) AS closeClaim;
    };
END WORKFLOW;
```

A microflow starts a flow by naming its first activity:

```sql
$Activated = ACTIVATE ADHOC ACTIVITY $Workflow TARGET Claims.WF_ResolveClaim.requestPhotos;
```

An edit that removes that activity (CE1613), puts another one before it in its
path (CE3742) or takes it out of the sub-process (CE9109) breaks the microflow;
`check -p` reports it as MDL108.

`check` holds an ad-hoc sub-process to the rules `mx check` 11.18 reports: the
completion condition is required (CE0126); a flow holds at least one activity
(CE4318), does not start or end with a jump (CE4322, CE4330) and does not end
with an activity of several outcomes (CE4325); no `END WORKFLOW`, boundary event
or nested ad-hoc sub-process inside (CE1844); and a jump stays in its flow
(CE4324, CE6682). A call to a microflow that returns a Boolean has two
outcomes, so it cannot end a flow: return nothing, or add an activity after it.
`ALTER WORKFLOW` cannot yet reach the activities inside an ad-hoc sub-process.

## Workflow Event Handlers

A handler runs a microflow whenever one of the listed events happens — a task
starting or ending, the workflow completing, failing or being aborted. Use one to
audit a process or react to it without adding activities to the flow.

```sql
mdl 1;
CREATE MICROFLOW HR.ACT_AuditTask (
  $WorkflowEvent: System.WorkflowEvent,
  $WorkflowRecord: System.WorkflowRecord,
  $WorkflowActivityRecord: System.WorkflowActivityRecord
) BEGIN END;

CREATE WORKFLOW HR.LeaveApproval
  PARAMETER $Request: HR.LeaveRequest
  ON WORKFLOW EVENTS (UserTaskStarted, UserTaskEnded) MICROFLOW HR.ACT_AuditTask AS 'Task audit'
  ON ANY WORKFLOW EVENT MICROFLOW HR.ACT_LogEvent AS 'OnAnyEvent'
BEGIN
  USER TASK Review 'Review the request'
    PAGE HR.ReviewPage
    OUTCOMES 'Approve' { } 'Reject' { };
END WORKFLOW;
```

- The handler microflow takes exactly `System.WorkflowEvent`,
  `System.WorkflowRecord` and `System.WorkflowActivityRecord`, in any order.
  Anything else fails the build with CE6691.
- **The build does not check event type names**: a handler listing a name that is
  not an event type builds cleanly and never runs for it. `mxcli check` refuses an
  unknown name (MDL-WF12) and, with a project, a type that project's Mendix
  version does not have. `mxcli syntax workflow.event-handlers` lists the types.
- `ON ANY WORKFLOW EVENT` stores every event type the project's Mendix version
  has — Studio Pro stores the list, not a flag — so it needs Mendix 11.6 or later.
  On older projects, name the types.
- `AS '...'` is the handler's description, which is how Studio Pro lists it.

## DROP WORKFLOW

```sql
DROP WORKFLOW HR.OnboardEmployee;
```

## Workflow Access

> **Not supported.** Mendix workflows do not have document-level `AllowedModuleRoles` (unlike microflows and pages). Workflow access is controlled through the microflow that triggers the workflow and UserTask targeting.

## See Also

- [Workflows](./workflows.md) -- overview and when to use workflows
- [Activity Types](./workflow-activities.md) -- details on each activity type
- [Workflow vs Microflow](./workflow-vs-microflow.md) -- choosing the right construct
