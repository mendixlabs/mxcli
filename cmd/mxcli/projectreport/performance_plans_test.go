// SPDX-License-Identifier: Apache-2.0

package projectreport

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// planEntry is one auto_explain entry as Postgres logs it in JSON format.
func planEntry(at, query string, ms float64) string {
	return at + " [1] LOG:  duration: " + fmt.Sprintf("%.3f", ms) + " ms  plan:\n\t{\n\t  \"Query Text\": \"" + query + "\",\n\t  \"Plan\": {\"Node Type\": \"Seq Scan\", \"Relation Name\": \"todo$task\"}\n\t}\n"
}

func writeLog(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pg-journeys.log")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// perfWithPlans runs one journey of two steps, 10:02:17–10:02:19 and
// 10:02:20–10:02:21 UTC, against a plan log, and renders the report.
func perfWithPlans(t *testing.T, log *PlanLog) (*PerformanceData, string) {
	t.Helper()
	t0 := time.Date(2026, 12, 8, 10, 2, 17, 0, time.UTC)
	rec := func(step string, from, to time.Duration) JourneyRecord {
		return JourneyRecord{Journey: "Tasks", Step: step, Start: t0.Add(from).Format(time.RFC3339Nano), End: t0.Add(to).Format(time.RFC3339Nano)}
	}
	d, err := CollectPerformance(PerformanceInput{
		Journeys: &JourneyLog{Records: []JourneyRecord{rec("open", 0, 2*time.Second), rec("filter", 3*time.Second, 4*time.Second)}},
		PlanLog:  log,
	})
	if err != nil {
		t.Fatal(err)
	}
	env, _ := NewEnvelope("performance", "x", "now", "t", d, PerformanceMethod, PerformanceLimits, nil)
	doc, _ := RenderPerformance(env, nil)
	var md bytes.Buffer
	_ = RenderMarkdown(&md, doc)
	return d, md.String()
}

// ako/mxcli#2939: plans logged before or after the journeys (the seed, a
// warm-up) are left out and counted; a plan in the run but in no step is
// kept with no step. A log time without milliseconds (log_line_prefix %t)
// still reads.
func TestPlansOutsideTheJourneysLeftOut(t *testing.T) {
	log, err := ReadPlanLog(writeLog(t,
		planEntry("2026-12-08 10:01:12.004 UTC", "INSERT INTO todo$task SELECT generate_series(1, 1000000)", 6440)+
			"2026-12-08 10:01:20.000 UTC [1] LOG:  checkpoint starting\n"+
			planEntry("2026-12-08 10:02:18.250 UTC", "SELECT * FROM todo$task WHERE owner = $1", 42)+
			planEntry("2026-12-08 10:02:19", "SELECT count(*) FROM todo$task", 30)+ // no zone: unreadable
			planEntry("2026-12-08 10:02:19 UTC", "SELECT 1 FROM todo$task", 25)+ // between the steps, %t
			planEntry("2026-12-08 10:05:00.000 UTC", "DELETE FROM todo$task", 90)))
	if err != nil {
		t.Fatal(err)
	}
	d, md := perfWithPlans(t, log)
	var got []string
	for _, p := range d.Plans {
		got = append(got, p.Query+" @ "+p.Step)
	}
	want := []string{
		"SELECT * FROM todo$task WHERE owner = $1 @ Tasks / open",
		"SELECT count(*) FROM todo$task @ ",
		"SELECT 1 FROM todo$task @ Tasks / open",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("plans:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if l := d.PlanLog; l == nil || l.Entries != 5 || l.Outside != 2 || l.UnknownTime != 1 {
		t.Errorf("plan log = %+v", d.PlanLog)
	}
	mustContain(t, md, "of 3", "2 plans logged outside the journeys were left out", "1 plan has a log time that could not be read")
	if strings.Contains(md, "generate_series") {
		t.Error("the seed's INSERT is in the report")
	}
}

// A log time in a zone Go does not know (it would read it as UTC) is not
// trusted: the plan is kept, and the report says to log in UTC.
func TestPlansUnknownZoneKept(t *testing.T) {
	log, err := ReadPlanLog(writeLog(t, planEntry("2026-12-08 11:02:18.250 XYZ", "SELECT 2", 42)))
	if err != nil {
		t.Fatal(err)
	}
	d, md := perfWithPlans(t, log)
	if len(d.Plans) != 1 || d.Plans[0].Step != "" || d.PlanLog.UnknownTime != 1 {
		t.Errorf("plans = %+v, log = %+v", d.Plans, d.PlanLog)
	}
	mustContain(t, md, "log_timezone = 'UTC'")
}

// ako/mxcli#2940: a log that was given but held no plan is not "no log".
func TestPlanLogStates(t *testing.T) {
	// No --plans.
	_, md := perfWithPlans(t, nil)
	mustContain(t, md, "no plans read (no Postgres log given)", "No plans were given")

	// A log with no auto_explain entry: nothing reached the threshold.
	quiet := strings.Repeat("2026-12-08 10:02:18.000 UTC [1] LOG:  statement: SELECT 1\n", 57)
	log, err := ReadPlanLog(writeLog(t, quiet))
	if err != nil {
		t.Fatal(err)
	}
	_, md = perfWithPlans(t, log)
	mustContain(t, md, "none in the log", "pg-journeys.log", "57 lines", "auto_explain.log_min_duration")
	if strings.Contains(md, "no Postgres log given") || strings.Contains(md, "No plans were given") {
		t.Errorf("a log that was given reads as none:\n%s", md)
	}

	// Plans in text format: not read as plans, and said so.
	text := "2026-12-08 10:02:18.250 UTC [1] LOG:  duration: 42.000 ms  plan:\n\tQuery Text: SELECT 1\n\tSeq Scan on \"todo$task\"  (cost=0.00..1.00 rows=1 width=4)\n" +
		"2026-12-08 10:02:18.900 UTC [1] LOG:  statement: SELECT 2\n"
	log, err = ReadPlanLog(writeLog(t, text))
	if err != nil {
		t.Fatal(err)
	}
	d, md := perfWithPlans(t, log)
	if len(d.Plans) != 0 || d.PlanLog.NotJSON != 1 {
		t.Errorf("text plans: %+v, log %+v", d.Plans, d.PlanLog)
	}
	mustContain(t, md, "auto_explain.log_format = json")

	// Plans, all outside the journeys.
	log, err = ReadPlanLog(writeLog(t, planEntry("2026-12-08 10:01:12.004 UTC", "INSERT INTO t SELECT 1", 6440)))
	if err != nil {
		t.Fatal(err)
	}
	_, md = perfWithPlans(t, log)
	mustContain(t, md, "none in the journeys", "1 plan logged outside the journeys was left out")
}
