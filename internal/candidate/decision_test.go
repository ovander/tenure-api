package candidate

import (
	"testing"

	"github.com/ovander/tenure-api/internal/period"
)

func TestPurgeAfter(t *testing.T) {
	ps := fixtureSet(t)
	months, err := ps.Int64("candidate.retention_months", period.NewDate(2026, 11, 30))
	if err != nil {
		t.Fatal(err)
	}
	m := int(months)
	for _, c := range []struct {
		name string
		on   period.Date
		want period.Date
	}{
		{"same day of a later month", period.NewDate(2026, 3, 15), period.NewDate(2026, 3, 15).AddMonthsClamped(m)},
		{"month end clamped", period.NewDate(2026, 11, 30), period.NewDate(2026, 11, 30).AddMonthsClamped(m)},
		{"across the year", period.NewDate(2026, 12, 31), period.NewDate(2026, 12, 31).AddMonthsClamped(m)},
	} {
		got := PurgeAfter(c.on, m)
		if got != c.want || !c.on.Before(got) {
			t.Errorf("%s: %s, want %s after %s", c.name, got, c.want, c.on)
		}
	}
}

func TestLaterOf(t *testing.T) {
	a, b := period.NewDate(2027, 2, 28), period.NewDate(2027, 5, 1)
	for _, c := range []struct{ x, y, want period.Date }{{a, b, b}, {b, a, b}, {a, a, a}} {
		if got := LaterOf(c.x, c.y); got != c.want {
			t.Errorf("LaterOf(%s, %s) = %s, want %s", c.x, c.y, got, c.want)
		}
	}
}
