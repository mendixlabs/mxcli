// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/mendixlabs/mxcli/model"
	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#1407: a channel stated in MDL (`Channel: '…'`) is written as the
// Channel's ChannelName verbatim, and the Channel carries exactly the property
// set Studio Pro writes (measured: the Studio Pro-authored publisher under
// docs/11-proposals/data/kafka-events), so the merge never has to complete it.
func TestBusinessEventChannelWrittenAsStudioProStoresIt_1407(t *testing.T) {
	const stated = "f2477dc90f714d69bb12df0df1ee9cce"
	svc := &model.BusinessEventService{
		Name: "OrdersEventService",
		Definition: &model.BusinessEventDefinition{
			ServiceName: "OrdersEventService",
			Channels: []*model.BusinessEventChannel{{
				ChannelName: stated,
				Messages: []*model.BusinessEventMessage{{
					MessageName: "OrderPlaceEvent", CanSubscribe: true,
					Attributes: []*model.BusinessEventAttribute{{AttributeName: "OrderId", AttributeType: "Long"}},
				}},
			}},
		},
	}
	raw, err := (&codec.Encoder{}).Encode(businessEventServiceToGen(svc))
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.M
	if err := bson.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	ours := firstChannel(t, doc)

	ref, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "11-proposals", "data", "kafka-events", "be-publisher-OrdersEventService.json"))
	if err != nil {
		t.Skipf("Studio Pro reference not found: %v", err)
	}
	var spDoc map[string]any
	if err := json.Unmarshal(ref, &spDoc); err != nil {
		t.Fatal(err)
	}
	sp := firstChannel(t, spDoc)

	if got := ours["ChannelName"]; got != stated {
		t.Errorf("ChannelName = %v, want the stated %q", got, stated)
	}
	if got, want := beChKeys(ours), beChKeys(sp); !beChEqual(got, want) {
		t.Errorf("Channel properties = %v, Studio Pro writes %v", got, want)
	}
}

// firstChannel is Definition.Channels[0] of a decoded service, the leading
// list-kind marker skipped.
func firstChannel(t *testing.T, svc map[string]any) map[string]any {
	t.Helper()
	def, ok := beChAsMap(svc["Definition"])
	if !ok {
		t.Fatalf("no Definition in %v", svc)
	}
	var list []any
	switch l := def["Channels"].(type) {
	case bson.A:
		list = l
	case []any:
		list = l
	}
	for _, item := range list {
		if m, ok := beChAsMap(item); ok {
			return m
		}
	}
	t.Fatalf("no channel in %v", def["Channels"])
	return nil
}

func beChAsMap(v any) (map[string]any, bool) {
	switch m := v.(type) {
	case bson.M:
		return m, true
	case map[string]any:
		return m, true
	case bson.D:
		out := map[string]any{}
		for _, e := range m {
			out[e.Key] = e.Value
		}
		return out, true
	}
	return nil, false
}

func beChKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func beChEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
