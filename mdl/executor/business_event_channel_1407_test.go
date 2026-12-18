// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"context"
	"strings"
	"testing"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/backend/mock"
	"github.com/mendixlabs/mxcli/mdl/linter"
	"github.com/mendixlabs/mxcli/mdl/visitor"
	"github.com/mendixlabs/mxcli/model"
)

// ako/mxcli#1407: a published service's channel is the Kafka topic
// (`businessevents.<channel id>.<space>`), and MDL had no way to state it.
// describe did not print it, so describe → exec into another project minted a
// new topic for every message, as did a drop + create and a message rename.
// `Channel: '<id>'` in a message's property list states it.

const sp1407 = "f2477dc90f714d69bb12df0df1ee9cce" // minted by Studio Pro (kafka-events reference)

func TestBusinessEventChannelParses_1407(t *testing.T) {
	s := parseBusinessEventService2490(t, `mdl 1;
create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: '`+sp1407+`', OrderId: Long) { publish (Entity: M.PBE_A); };
  message B (OrderId: Long, Channel: 'orders.shipped') { publish (Entity: M.PBE_B); };
  message C (OrderId: Long) { publish (Entity: M.PBE_C); };
};`)
	if len(s.Messages) != 3 {
		t.Fatalf("messages = %d", len(s.Messages))
	}
	for i, want := range []string{sp1407, "orders.shipped", ""} {
		m := s.Messages[i]
		if m.Channel != want {
			t.Errorf("message %s: Channel = %q, want %q", m.MessageName, m.Channel, want)
		}
		if len(m.Attributes) != 1 || m.Attributes[0].Name != "OrderId" {
			t.Errorf("message %s: Channel must not become an attribute: %+v", m.MessageName, m.Attributes)
		}
	}
}

func TestBusinessEventChannelParseErrors_1407(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"consumed service", `create business event service M.Client (Contract: $$asyncapi: 2.2.0$$) {
  consume OrderPlaced (Entity: M.CBE_X, Microflow: M.H, Channel: 'abc');
};`, "takes its channel from the"},
		{"on an operation", `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Ref: Long) { publish (Entity: M.PBE_A, Channel: 'abc'); };
};`, "Channel is not a property here"},
		{"twice", `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: 'a', Channel: 'b', Ref: Long) { publish (Entity: M.PBE_A); };
};`, "states Channel twice"},
		{"unknown key", `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Topic: 'a', Ref: Long) { publish (Entity: M.PBE_A); };
};`, `unknown property "Topic"`},
		{"no attributes", `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: 'a') { publish (Entity: M.PBE_A); };
};`, "has no attributes"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, errs := visitor.Build(c.src)
			if len(errs) == 0 {
				t.Fatalf("want a parse error containing %q, got none", c.want)
			}
			var all []string
			for _, e := range errs {
				all = append(all, e.Error())
			}
			if !strings.Contains(strings.Join(all, "\n"), c.want) {
				t.Errorf("want an error containing %q, got %v", c.want, all)
			}
		})
	}
}

// MDL-BE09 (format) and MDL-BE10 (two messages on one channel), what check
// says without a project.
func TestBusinessEventChannelRules_1407(t *testing.T) {
	cases := []struct{ name, channels, rule, want string }{
		// Measured on mx 11.17.0: mx check passes every one of these; an
		// empty or non-topic id breaks the topic the runtime derives.
		{"empty", `''|'b'`, "MDL-BE09", "empty"},
		{"space and punctuation", `'Orders Placed!'|'b'`, "MDL-BE09", "Kafka topic"},
		{"colon and slash", `'x:y/z'|'b'`, "MDL-BE09", "Kafka topic"},
		// Measured: mxbuild --target=deploy fails "An item with the same key
		// has already been added. Key: <channel>"; mx check passes.
		{"duplicate in one service", `'` + sp1407 + `'|'` + sp1407 + `'`, "MDL-BE10", "both"},
		// Controls: Studio Pro's shape, a dashed UUID, a dotted name.
		{"Studio Pro shape", `'` + sp1407 + `'|'0123abcd-0000-1111-2222-333344445555'`, "", ""},
		{"dotted name", `'orders.placed'|'orders-shipped_v2'`, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ch := strings.Split(c.channels, "|")
			src := "mdl 1;\ncreate business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {\n" +
				"  message A (Channel: " + ch[0] + ", Ref: Long) { publish (Entity: M.PBE_A); };\n" +
				"  message B (Channel: " + ch[1] + ", Ref: Long) { publish (Entity: M.PBE_B); };\n};"
			prog, errs := visitor.Build(src)
			if len(errs) > 0 {
				t.Fatalf("parse: %v", errs[0])
			}
			var got []linter.Violation
			for _, v := range ValidateProgram(prog, "") {
				if strings.HasPrefix(v.RuleID, "MDL-BE09") || strings.HasPrefix(v.RuleID, "MDL-BE10") {
					got = append(got, v)
				}
			}
			if c.rule == "" {
				if len(got) != 0 {
					t.Errorf("control must pass, got %s: %s", got[0].RuleID, got[0].Message)
				}
				return
			}
			if len(got) != 1 || got[0].RuleID != c.rule || got[0].Severity != linter.SeverityError ||
				!strings.Contains(got[0].Message, c.want) {
				t.Fatalf("want one %s error containing %q, got %+v", c.rule, c.want, got)
			}
		})
	}
}

// Two services of one script on one channel: one topic for two services'
// events. mx check and the deployment extension both accept it (measured), and
// the runtime derives the same topic for both.
func TestBusinessEventChannelDuplicateAcrossScript_1407(t *testing.T) {
	prog, errs := visitor.Build(`mdl 1;
create business event service M.One (ServiceName: 'One', EventNamePrefix: '') {
  message A (Channel: '` + sp1407 + `', Ref: Long) { publish (Entity: M.PBE_A); };
};
create business event service M.Two (ServiceName: 'Two', EventNamePrefix: '') {
  message B (Channel: '` + sp1407 + `', Ref: Long) { publish (Entity: M.PBE_B); };
};`)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	ctx, _ := newMockCtx(t)
	got := businessEventChannelClashes(ctx, prog)
	if len(got) != 1 || !strings.Contains(got[0].Error(), "M.One") || !strings.Contains(got[0].Error(), "MDL-BE10") {
		t.Fatalf("want one MDL-BE10 naming M.One, got %v", got)
	}
}

func channelMock1407(t *testing.T, stored ...*model.BusinessEventService) (*ExecContext, **model.BusinessEventService) {
	t.Helper()
	mod := mkModule("M")
	h := mkHierarchy(mod)
	for _, s := range stored {
		s.ContainerID = mod.ID
		withContainer(h, s.ContainerID, mod.ID)
	}
	written := new(*model.BusinessEventService)
	mb := &mock.MockBackend{
		IsConnectedFunc: func() bool { return true },
		ListModulesFunc: func() ([]*model.Module, error) { return []*model.Module{mod}, nil },
		ListBusinessEventServicesFunc: func() ([]*model.BusinessEventService, error) {
			return stored, nil
		},
		CreateBusinessEventServiceFunc: func(svc *model.BusinessEventService) error { *written = svc; return nil },
		UpdateBusinessEventServiceFunc: func(svc *model.BusinessEventService) error { *written = svc; return nil },
	}
	ctx, _ := newMockCtx(t, withBackend(mb), withHierarchy(h))
	return ctx, written
}

func storedService1407(name string, channels map[string]string) *model.BusinessEventService {
	def := &model.BusinessEventDefinition{ServiceName: name}
	for msg, ch := range channels {
		def.Channels = append(def.Channels, &model.BusinessEventChannel{
			BaseElement: model.BaseElement{ID: model.ID("ch-" + msg)},
			ChannelName: ch,
			Messages:    []*model.BusinessEventMessage{{BaseElement: model.BaseElement{ID: model.ID("msg-" + msg)}, MessageName: msg}},
		})
	}
	return &model.BusinessEventService{BaseElement: model.BaseElement{ID: nextID("bes")}, Name: name, Definition: def}
}

func channelsOf(svc *model.BusinessEventService) map[string]*model.BusinessEventChannel {
	out := map[string]*model.BusinessEventChannel{}
	for _, ch := range svc.Definition.Channels {
		for _, m := range ch.Messages {
			out[m.MessageName] = ch
		}
	}
	return out
}

// A stated channel is written as stated, on a create.
func TestBusinessEventChannelStatedIsWritten_1407(t *testing.T) {
	ctx, written := channelMock1407(t)
	assertNoError(t, createBusinessEventService(ctx, parseBusinessEventService2490(t, `mdl 1;
create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: '`+sp1407+`', Ref: Long) { publish (Entity: M.PBE_A); };
  message B (Ref: Long) { publish (Entity: M.PBE_B); };
};`)))
	chs := channelsOf(*written)
	if chs["A"].ChannelName != sp1407 {
		t.Errorf("A's channel = %q, want the stated %q", chs["A"].ChannelName, sp1407)
	}
	if chs["B"].ChannelName == "" || chs["B"].ChannelName == sp1407 {
		t.Errorf("B states none and must get a fresh channel, got %q", chs["B"].ChannelName)
	}
}

// A renamed message that states its channel keeps the topic and the stored
// channel's $ID; the control (no Channel) is a new topic, as documented.
func TestBusinessEventChannelSurvivesRename_1407(t *testing.T) {
	for _, stated := range []bool{true, false} {
		ctx, written := channelMock1407(t, storedService1407("Bus", map[string]string{"OrderPlaced": sp1407}))
		prop := ""
		if stated {
			prop = "Channel: '" + sp1407 + "', "
		}
		assertNoError(t, createBusinessEventService(ctx, parseBusinessEventService2490(t, `mdl 1;
create or modify business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message OrderCreated (`+prop+`Ref: Long) { publish (Entity: M.PBE_A); };
};`)))
		ch := channelsOf(*written)["OrderCreated"]
		if stated && (ch.ChannelName != sp1407 || ch.ID != "ch-OrderPlaced") {
			t.Errorf("stated: renamed message got (%q, %q), want the stored (%q, ch-OrderPlaced)", ch.ChannelName, ch.ID, sp1407)
		}
		if !stated && ch.ChannelName == sp1407 {
			t.Errorf("control: a renamed message without Channel is a new channel, got the stored one")
		}
	}
}

// A message that states nothing must not keep its stored channel when another
// message of the statement states that channel: the stated one wins, the
// silent one is minted, and no two channels share a topic.
func TestBusinessEventChannelStatedWinsOverCarry_1407(t *testing.T) {
	ctx, written := channelMock1407(t, storedService1407("Bus", map[string]string{"A": sp1407}))
	assertNoError(t, createBusinessEventService(ctx, parseBusinessEventService2490(t, `mdl 1;
create or modify business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Ref: Long) { publish (Entity: M.PBE_A); };
  message B (Channel: '`+sp1407+`', Ref: Long) { publish (Entity: M.PBE_B); };
};`)))
	chs := channelsOf(*written)
	if chs["B"].ChannelName != sp1407 || chs["B"].ID != "ch-A" {
		t.Errorf("B states the channel: got (%q, %q)", chs["B"].ChannelName, chs["B"].ID)
	}
	if chs["A"].ChannelName == sp1407 || chs["A"].ID == "ch-A" {
		t.Errorf("A was handed the channel B states: (%q, %q)", chs["A"].ChannelName, chs["A"].ID)
	}
}

// exec refuses what check refuses, and a channel another stored service
// already uses — so --no-check cannot write two services onto one topic.
func TestBusinessEventChannelExecRefuses_1407(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"format", `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: 'Orders Placed!', Ref: Long) { publish (Entity: M.PBE_A); };
};`, "Kafka topic"},
		{"duplicate in the statement", `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: 'abc', Ref: Long) { publish (Entity: M.PBE_A); };
  message B (Channel: 'abc', Ref: Long) { publish (Entity: M.PBE_B); };
};`, "both"},
		{"another service's channel", `create business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: '` + sp1407 + `', Ref: Long) { publish (Entity: M.PBE_A); };
};`, "M.Other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, written := channelMock1407(t, storedService1407("Other", map[string]string{"X": sp1407}))
			err := createBusinessEventService(ctx, parseBusinessEventService2490(t, "mdl 1;\n"+c.src))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want a refusal containing %q, got %v", c.want, err)
			}
			if *written != nil {
				t.Error("the service was written")
			}
		})
	}
	// Control: the service's own stored channel is not a clash on a rewrite.
	ctx, written := channelMock1407(t, storedService1407("Bus", map[string]string{"A": sp1407}))
	assertNoError(t, createBusinessEventService(ctx, parseBusinessEventService2490(t, `mdl 1;
create or modify business event service M.Bus (ServiceName: 'Bus', EventNamePrefix: '') {
  message A (Channel: '`+sp1407+`', Ref: Long) { publish (Entity: M.PBE_A); };
};`)))
	if *written == nil {
		t.Fatal("control: the rewrite of the service's own channel was refused")
	}
}

// describe prints every message's channel, the printed statement parses, and
// it states the same channels. A channel Studio Pro shares between two
// messages is printed once, for the first: exec hands a stored channel out once.
func TestDescribeBusinessEventChannel_1407(t *testing.T) {
	svc := &model.BusinessEventService{
		BaseElement: model.BaseElement{ID: nextID("bes")},
		Name:        "Bus",
		Definition: &model.BusinessEventDefinition{ServiceName: "Bus", Channels: []*model.BusinessEventChannel{
			{ChannelName: sp1407, Messages: []*model.BusinessEventMessage{
				{MessageName: "A", Attributes: []*model.BusinessEventAttribute{{AttributeName: "Ref", AttributeType: "Long"}}},
				{MessageName: "B", Attributes: []*model.BusinessEventAttribute{{AttributeName: "Ref", AttributeType: "Long"}}},
			}},
			{ChannelName: "orders.shipped", Messages: []*model.BusinessEventMessage{
				{MessageName: "C", Attributes: []*model.BusinessEventAttribute{{AttributeName: "Ref", AttributeType: "Long"}}},
			}},
		}},
	}
	out := describedService2490(t, svc)
	for _, want := range []string{
		"message A (Channel: '" + sp1407 + "', Ref: Long) {",
		"message B (Ref: Long) {",
		"message C (Channel: 'orders.shipped', Ref: Long) {",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("describe lacks %q:\n%s", want, out)
		}
	}
	s := parseBusinessEventService2490(t, out)
	if s.Messages[0].Channel != sp1407 || s.Messages[1].Channel != "" || s.Messages[2].Channel != "orders.shipped" {
		t.Errorf("round trip channels = %q, %q, %q", s.Messages[0].Channel, s.Messages[1].Channel, s.Messages[2].Channel)
	}
}

// End to end on real projects: describe from one, exec into a FRESH one, and
// the topic is the same; re-running the described statement is Unchanged. The
// control is the same statement with the Channel stripped: a new topic.
func TestBusinessEventChannelDescribeIntoFreshProject_1407(t *testing.T) {
	const setup = `mdl 1;
create entity MyFirstModule.PBE_Ch1407 (OrderId: Long);
`
	const svc = `create business event service MyFirstModule.Ch1407 (ServiceName: 'Ch1407', EventNamePrefix: '')
{
  message OrderCreated (OrderId: long) { publish (Entity: MyFirstModule.PBE_Ch1407); };
};`
	src, srcOut, _ := openPedAppCopy(t)
	if err := afRun(t, src, setup+svc); err != nil {
		t.Fatalf("source: %v\n%s", err, srcOut.String())
	}
	channel := func(exec *Executor) string {
		t.Helper()
		all, err := exec.newExecContext(context.Background()).Backend.ListBusinessEventServices()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			if s.Name == "Ch1407" && s.Definition != nil && len(s.Definition.Channels) == 1 {
				return s.Definition.Channels[0].ChannelName
			}
		}
		t.Fatal("Ch1407 not found")
		return ""
	}
	want := channel(src)
	srcOut.Reset()
	if err := src.Execute(&ast.DescribeStmt{ObjectType: ast.DescribeBusinessEventService, Name: ast.QualifiedName{Module: "MyFirstModule", Name: "Ch1407"}}); err != nil {
		t.Fatal(err)
	}
	described := srcOut.String()
	if !strings.Contains(described, "Channel: '"+want+"'") {
		t.Fatalf("describe does not state the channel %q:\n%s", want, described)
	}

	for _, stated := range []bool{true, false} {
		script := described
		if !stated {
			script = strings.Replace(described, "Channel: '"+want+"', ", "", 1)
		}
		dst, dstOut, dir := openPedAppCopy(t)
		if err := afRun(t, dst, setup+script); err != nil {
			t.Fatalf("fresh project: %v\n%s", err, dstOut.String())
		}
		got := channel(dst)
		if stated && got != want {
			t.Errorf("describe → exec into a fresh project moved the topic: %q, want %q", got, want)
		}
		if !stated {
			if got == want {
				t.Errorf("control: without Channel a fresh project must mint a new channel, got the source's %q", got)
			}
			continue
		}
		before := projectFiles(t, dir)
		dstOut.Reset()
		if err := afRun(t, dst, script); err != nil {
			t.Fatalf("re-run: %v", err)
		}
		if changed := diffProjectFiles(before, projectFiles(t, dir)); len(changed) != 0 {
			t.Errorf("re-run of the described statement wrote %v", changed)
		}
		if !strings.Contains(dstOut.String(), "Unchanged business event service") {
			t.Errorf("re-run must report Unchanged, got:\n%s", dstOut.String())
		}
		// drop + create keeps it too.
		dstOut.Reset()
		recreate := strings.Replace(strings.TrimPrefix(script, "mdl 1;\n"), "create or modify", "create", 1)
		if err := afRun(t, dst, "mdl 1;\ndrop business event service MyFirstModule.Ch1407;\n"+recreate); err != nil {
			t.Fatalf("drop + create: %v\n%s", err, dstOut.String())
		}
		if got := channel(dst); got != want {
			t.Errorf("drop + create moved the topic: %q, want %q", got, want)
		}
	}
}
