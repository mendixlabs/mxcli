// SPDX-License-Identifier: Apache-2.0

package modelsdkbackend

import (
	"reflect"
	"testing"

	"github.com/mendixlabs/mxcli/modelsdk/codec"
	"github.com/mendixlabs/mxcli/modelsdk/element"
	genMf "github.com/mendixlabs/mxcli/modelsdk/gen/microflows"
	"github.com/mendixlabs/mxcli/sdk/microflows"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// ako/mxcli#3310 (upstream mendixlabs/mxcli#2251): a flow Studio Pro draws
// with orthogonal lines stores a Microflows$OrthogonalPath line, not a
// BezierCurve. The reader saw only BezierCurve, so describe printed no line
// style and a drop + create rebuilt every line as a curve.
//
// SegmentPositions is a typed array — an int32 list marker, then one int64 per
// bent segment — although modelsdk/gen binds it as a string, so the gen getter
// cannot read it.

func orthogonalFlowRaw(segments bson.A) bson.Raw {
	return mustMarshalFlow(bson.D{
		{Key: "$ID", Value: "flow-1"},
		{Key: "$Type", Value: "Microflows$SequenceFlow"},
		{Key: "Line", Value: bson.D{
			{Key: "$ID", Value: "line-1"},
			{Key: "$Type", Value: "Microflows$OrthogonalPath"},
			{Key: "SegmentPositions", Value: segments},
		}},
	})
}

func TestOrthogonalPath_ReadsLineStyleAndSegments_3310(t *testing.T) {
	for _, tc := range []struct {
		name     string
		segments bson.A
		want     []int
	}{
		{"auto-routed", bson.A{int32(1)}, nil},
		{"two bent segments", bson.A{int32(1), int64(525), int64(281)}, []int{525, 281}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flow := decodeSequenceFlow(t, orthogonalFlowRaw(tc.segments))
			got := flowsFromGen([]element.Element{flow})
			if len(got) != 1 {
				t.Fatalf("read %d flows, want 1", len(got))
			}
			if !got[0].Orthogonal {
				t.Fatalf("flow read as a bezier curve — an OrthogonalPath line must read as orthogonal, " +
					"or describe cannot say so and a rebuild turns it into a curve")
			}
			if !reflect.DeepEqual(got[0].SegmentPositions, tc.want) {
				t.Errorf("SegmentPositions = %v, want %v", got[0].SegmentPositions, tc.want)
			}
		})
	}
}

// encodedLine writes f the way the microflow writer does and returns the
// flow's Line document as stored.
func encodedLine(t *testing.T, f *microflows.SequenceFlow, v flowVersion) bson.Raw {
	t.Helper()
	raw, err := (&codec.Encoder{}).Encode(sequenceFlowToGen(f, v))
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	line, ok := bson.Raw(raw).Lookup("Line").DocumentOK()
	if !ok {
		t.Fatalf("encoded flow has no Line document: %s", bson.Raw(raw))
	}
	return line
}

func TestOrthogonalPath_WritesLineStyleAndSegments_3310(t *testing.T) {
	for _, tc := range []struct {
		name     string
		segments []int
		want     bson.A
	}{
		{"auto-routed", nil, bson.A{int32(1)}},
		{"two bent segments", []int{525, 281}, bson.A{int32(1), int64(525), int64(281)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := encodedLine(t, &microflows.SequenceFlow{Orthogonal: true, SegmentPositions: tc.segments}, newestFlowVersion)
			if typ := line.Lookup("$Type").StringValue(); typ != "Microflows$OrthogonalPath" {
				t.Fatalf("Line $Type = %q, want Microflows$OrthogonalPath", typ)
			}
			if _, err := line.LookupErr("OriginControlVector"); err == nil {
				t.Errorf("an orthogonal line carries bezier vectors: %s", line)
			}
			arr, ok := line.Lookup("SegmentPositions").ArrayOK()
			if !ok {
				t.Fatalf("SegmentPositions is not an array: %s", line)
			}
			vals, _ := arr.Values()
			if len(vals) != len(tc.want) {
				t.Fatalf("SegmentPositions = %v, want %v", vals, tc.want)
			}
			for i, v := range vals {
				switch w := tc.want[i].(type) {
				case int32:
					if got, ok := v.Int32OK(); !ok || got != w {
						t.Errorf("SegmentPositions[%d] = %v, want int32 %d (the list marker)", i, v, w)
					}
				case int64:
					if got, ok := v.Int64OK(); !ok || got != w {
						t.Errorf("SegmentPositions[%d] = %v, want int64 %d", i, v, w)
					}
				}
			}
			if _, err := line.LookupErr("$ID"); err != nil {
				t.Errorf("Line has no $ID: %s", line)
			}
		})
	}
}

// Read back what the writer stored: the round trip the rebuild depends on.
func TestOrthogonalPath_WriteThenReadRoundTrips_3310(t *testing.T) {
	in := &microflows.SequenceFlow{Orthogonal: true, SegmentPositions: []int{300}}
	raw, err := (&codec.Encoder{}).Encode(sequenceFlowToGen(in, newestFlowVersion))
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	got := flowsFromGen([]element.Element{decodeSequenceFlow(t, bson.Raw(raw))})
	if len(got) != 1 || !got[0].Orthogonal || !reflect.DeepEqual(got[0].SegmentPositions, []int{300}) {
		t.Fatalf("read back %+v, want an orthogonal flow with segment 300", got[0])
	}
}

// A bezier flow is unchanged: the default stays a BezierCurve.
func TestOrthogonalPath_BezierFlowStaysBezier_3310(t *testing.T) {
	line := encodedLine(t, &microflows.SequenceFlow{OriginControlVector: "40;-90"}, newestFlowVersion)
	if typ := line.Lookup("$Type").StringValue(); typ != "Microflows$BezierCurve" {
		t.Fatalf("Line $Type = %q, want Microflows$BezierCurve", typ)
	}
}

// Before 10.16 a flow has no Line and so no OrthogonalPath; the flow is written
// in the shape that version stores rather than with a type it cannot load.
func TestOrthogonalPath_BeforeLineVersionWritesVectors_3310(t *testing.T) {
	g := sequenceFlowToGen(&microflows.SequenceFlow{Orthogonal: true}, flowVersion{major: 10, minor: 12}).(*genMf.SequenceFlow)
	if g.Line() != nil {
		t.Fatalf("a 10.12 flow was given a Line (%T)", g.Line())
	}
	if g.OriginBezierVector() != "0;0" {
		t.Errorf("OriginBezierVector = %q, want 0;0", g.OriginBezierVector())
	}
}
