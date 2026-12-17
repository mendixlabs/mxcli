// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	mdlerrors "github.com/mendixlabs/mxcli/mdl/errors"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/model"
)

// The two rules for a stated business event channel (`Channel: '…'`,
// ako/mxcli#1407). The BusinessEvents module derives the Kafka topic from it —
// `[<ByokTopicPrefix>.]businessevents.<channel>.<EventBrokerSpace>` — so the
// channel is held to what makes a topic, and no two messages may share one.
const (
	businessEventChannelFormatRule    = "MDL-BE09"
	businessEventChannelDuplicateRule = "MDL-BE10"
)

// kafkaTopicChars is the character set Kafka accepts in a topic name. The
// channel is embedded in the topic as it is, so a channel outside it makes a
// topic the broker refuses.
var kafkaTopicChars = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// businessEventChannelProblem is why a stated channel cannot be a topic, or "".
//
// Measured on mx 11.17.0 with BusinessEvents 3.12.1: mx check accepts any
// string here — Studio Pro's own 32-hex shape, a dashed UUID, `orders.placed`,
// `Orders Placed!`, `x:y/z` and an empty one — and the deployment carries it
// into the published AsyncAPI contract verbatim. The platform does not judge
// it; the broker does, at run time.
func businessEventChannelProblem(channel string) string {
	switch {
	case channel == "":
		return "is empty: the channel is what the topic is named after (businessevents.<channel>.<space>), so an empty one is no topic, and every service with one would share it"
	case !kafkaTopicChars.MatchString(channel):
		return fmt.Sprintf("'%s' cannot be part of a Kafka topic name (businessevents.<channel>.<space>): use letters, digits, '.', '_' and '-' only. mx check accepts it; the broker refuses the topic at run time", channel)
	}
	return ""
}

// validateBusinessEventChannels (MDL-BE09, MDL-BE10) judges the channels one
// published service statement states: each must make a topic, and two of its
// messages on one channel is measured to fail the deployment — mxbuild
// --target=deploy 11.17.0: "Extension BusinessEvents deployment failed!
// System.ArgumentException: An item with the same key has already been added.
// Key: <channel>" — while mx check passes it.
func validateBusinessEventChannels(stmt ast.Statement) []linter.Violation {
	s, ok := stmt.(*ast.CreateBusinessEventServiceStmt)
	if !ok || s.IsConsumer() {
		return nil
	}
	loc := linter.Location{Module: s.Name.Module, DocumentType: "business event service", DocumentName: s.Name.Name}
	var out []linter.Violation
	first := map[string]string{}
	for _, msg := range s.Messages {
		if !msg.ChannelSet {
			continue
		}
		if p := businessEventChannelProblem(msg.Channel); p != "" {
			out = append(out, linter.Violation{
				RuleID: businessEventChannelFormatRule, Severity: linter.SeverityError, Location: loc,
				Message: fmt.Sprintf("business event service %s, message %s: Channel %s", s.Name.String(), msg.MessageName, p),
				Suggestion: "state the channel the producing app already uses (describe prints it), or leave Channel out " +
					"and a channel is kept or minted",
			})
			continue
		}
		if other, dup := first[msg.Channel]; dup {
			out = append(out, linter.Violation{
				RuleID: businessEventChannelDuplicateRule, Severity: linter.SeverityError, Location: loc,
				Message: fmt.Sprintf("business event service %s: messages %s and %s both state Channel '%s'. mx check "+
					"accepts it; the deployment fails (\"An item with the same key has already been added. Key: %[4]s\")",
					s.Name.String(), other, msg.MessageName, msg.Channel),
				Suggestion: "give each message its own channel, or leave Channel out of one and a fresh one is minted",
			})
			continue
		}
		first[msg.Channel] = msg.MessageName
	}
	return out
}

// businessEventChannelOwner is where a channel is already used: the service
// and message holding it.
type businessEventChannelOwner struct{ service, message string }

// storedBusinessEventChannels is every channel the project's published
// services hold, by channel name, leaving out the services skip names (lower-
// cased Module.Name): the ones the caller is about to rewrite or drop.
func storedBusinessEventChannels(ctx *ExecContext, services []*model.BusinessEventService, skip map[string]bool) map[string]businessEventChannelOwner {
	out := map[string]businessEventChannelOwner{}
	h, err := getHierarchy(ctx)
	if err != nil || h == nil {
		return out
	}
	for _, svc := range services {
		if svc.Definition == nil {
			continue
		}
		qn := h.GetModuleName(h.FindModuleID(svc.ContainerID)) + "." + svc.Name
		if skip[strings.ToLower(qn)] {
			continue
		}
		for _, ch := range svc.Definition.Channels {
			if ch.ChannelName == "" || len(ch.Messages) == 0 {
				continue
			}
			if _, seen := out[ch.ChannelName]; !seen {
				out[ch.ChannelName] = businessEventChannelOwner{qn, ch.Messages[0].MessageName}
			}
		}
	}
	return out
}

// businessEventChannelClashMessage is MDL-BE10 for a channel another service
// already uses. Neither mx check nor the deployment refuses it (measured on
// 11.17.0: two services on one channel deploy, each contract naming it), and
// the runtime derives one topic for both, so each service's subscribers
// receive the other's events.
func businessEventChannelClashMessage(svc, msg, channel string, owner businessEventChannelOwner) string {
	return fmt.Sprintf("[%s] business event service %s, message %s: Channel '%s' is already the channel of %s, message %s. "+
		"mx check and the deployment accept it, and the runtime derives one topic (businessevents.%[4]s.<space>) for "+
		"both, so each service's subscribers receive the other's events. Give the message its own channel",
		businessEventChannelDuplicateRule, svc, msg, channel, owner.service, owner.message)
}

// businessEventChannelClashes (MDL-BE10) is a channel the script states that
// another service already uses — one created earlier in the script, or stored
// in the project and neither rewritten nor dropped by the script.
func businessEventChannelClashes(ctx *ExecContext, prog *ast.Program) []error {
	if prog == nil {
		return nil
	}
	skip := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreateBusinessEventServiceStmt:
			skip[strings.ToLower(s.Name.String())] = true
		case *ast.DropBusinessEventServiceStmt:
			skip[strings.ToLower(s.Name.String())] = true
		}
	}
	owners := map[string]businessEventChannelOwner{}
	if ctx != nil && ctx.Connected() && ctx.Backend != nil {
		if services, err := ctx.Backend.ListBusinessEventServices(); err == nil {
			owners = storedBusinessEventChannels(ctx, services, skip)
		}
	}
	var errs []error
	for i, stmt := range prog.Statements {
		s, ok := stmt.(*ast.CreateBusinessEventServiceStmt)
		if !ok || s.IsConsumer() {
			continue
		}
		mine := map[string]bool{}
		for _, msg := range s.Messages {
			if msg.Channel == "" {
				continue
			}
			if owner, used := owners[msg.Channel]; used && !strings.EqualFold(owner.service, s.Name.String()) {
				errs = append(errs, mdlerrors.NewValidationf("statement %d: %s", i+1,
					businessEventChannelClashMessage(s.Name.String(), msg.MessageName, msg.Channel, owner)))
			}
			mine[msg.Channel] = true
		}
		// What this statement states is this service's from here on.
		for ch := range mine {
			for _, msg := range s.Messages {
				if msg.Channel == ch {
					owners[ch] = businessEventChannelOwner{s.Name.String(), msg.MessageName}
					break
				}
			}
		}
	}
	return errs
}

// refuseBusinessEventChannels is the exec handler's verdict on a published
// service's stated channels: MDL-BE09/BE10 for the statement, and MDL-BE10
// against every other published service stored in the project. services is
// the project's list, the service being rewritten among them.
func refuseBusinessEventChannels(ctx *ExecContext, stmt *ast.CreateBusinessEventServiceStmt, services []*model.BusinessEventService) error {
	if v := firstBlockingViolation(validateBusinessEventChannels(stmt)); v != nil {
		return mdlerrors.NewValidationf("%s — %s", v.Message, v.Suggestion)
	}
	owners := storedBusinessEventChannels(ctx, services, map[string]bool{strings.ToLower(stmt.Name.String()): true})
	var clashes []string
	for _, msg := range stmt.Messages {
		if owner, used := owners[msg.Channel]; used && msg.Channel != "" {
			clashes = append(clashes, businessEventChannelClashMessage(stmt.Name.String(), msg.MessageName, msg.Channel, owner))
		}
	}
	if len(clashes) > 0 {
		sort.Strings(clashes)
		return mdlerrors.NewValidationf("%s", strings.Join(clashes, "; "))
	}
	return nil
}
