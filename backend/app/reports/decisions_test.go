package reports

import (
	"strings"
	"testing"
	"time"
)

func TestSummariseMatchesAHandCount(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	after := func(h int) *time.Time { v := at.Add(time.Duration(h) * time.Hour); return &v }
	one, two := int64(1), int64(2)
	row := func(status string, rule *int64, decided *time.Time) Decision {
		return Decision{Type: "LEAVE", Status: status, RuleID: rule, SubmittedAt: at, DecidedAt: decided}
	}
	s, top := Summarise([]Decision{
		row("AUTO_APPROVED", &one, after(0)),
		row("APPROVED", &two, after(2)),
		row("REJECTED", &two, after(10)),
		row("AUTO_REJECTED", &two, nil),
		row("PENDING", nil, nil),
		row("CANCELLED", &one, nil),
	})
	if s.Requests != 5 || s.AutoApproved != 1 || s.ByPerson != 2 || s.AutoRejected != 1 || s.Pending != 1 || s.Cancelled != 1 {
		t.Fatalf("counts: %+v", s)
	}
	if s.AutoRatePercent != 20 || s.Timed != 2 || s.Untimed != 1 || s.MedianHours == nil || *s.MedianHours != 6 {
		t.Fatalf("rate and median: %+v", s)
	}
	if len(top) != 3 || *top[0].RuleID != 2 || top[0].Requests != 3 || top[1].AutoApproved != 1 {
		t.Fatalf("top rules: %+v", top)
	}
}

func TestEmptyRange(t *testing.T) {
	s, top := Summarise(nil)
	if s.MedianHours != nil || s.AutoRatePercent != 0 || top == nil {
		t.Fatalf("%+v %v", s, top)
	}
}

func TestCSVDoesNotRunFormulas(t *testing.T) {
	out := CSV([]Decision{{Type: "LEAVE", ID: 7, Employee: `=HYPERLINK("x")`, Status: "PENDING", Value: 2}})
	if !strings.Contains(out, `"'=HYPERLINK(""x"")"`) || strings.Count(out, "\n") != 2 {
		t.Fatalf("csv: %q", out)
	}
}

func TestReportRange(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	if from, to, err := reportRange("", "", now); err != nil || from != "2026-11-27" || to != "2026-12-26" {
		t.Fatal(from, to, err)
	}
	for _, bad := range [][2]string{{"2026-12-02", "2026-12-01"}, {"yesterday", ""}, {"2025-01-01", "2026-12-01"}} {
		if _, _, err := reportRange(bad[0], bad[1], now); err == nil {
			t.Fatalf("%v was accepted", bad)
		}
	}
}
