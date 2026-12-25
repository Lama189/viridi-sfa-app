package visits

import (
	"strings"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/shopspring/decimal"
)

func TestOrderPointsForVisit(t *testing.T) {
	point := func(name string, lat, lon float64) *domain.RetailPoint {
		p, _ := domain.NewRetailPoint(name, name, domain.ClientTypeB)
		if lat != 0 {
			la, lo := decimal.NewFromFloat(lat), decimal.NewFromFloat(lon)
			p.Latitude, p.Longitude = &la, &lo
		}
		return p
	}
	var names []string
	for _, p := range orderPointsForVisit([]*domain.RetailPoint{
		point("z", 0, 0), point("south", 41.0, 69.0), point("a", 0, 0),
		point("north", 41.3, 69.0), point("far", 41.2, 69.9), point("middle", 41.1, 69.0),
	}) {
		names = append(names, p.Name)
	}
	if got := strings.Join(names, " "); got != "north middle south far a z" {
		t.Fatalf("unexpected order: %s", got)
	}
}

func TestRouteDates(t *testing.T) {
	friday := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	sunday := friday.AddDate(0, 0, 2)
	for _, tc := range []struct {
		start domain.RouteGenerationStart
		now   time.Time
		want  string
	}{
		{domain.RouteStartToday, friday, "25 26 27"},
		{domain.RouteStartTomorrow, friday, "26 27"},
		{domain.RouteStartToday, sunday, "27"},
		{domain.RouteStartTomorrow, sunday, ""},
		{domain.RouteStartNextWeek, sunday, "28 29 30 31 01 02 03"},
	} {
		var days []string
		for _, d := range routeDates(tc.start, tc.now) {
			days = append(days, d.Format("02"))
		}
		if got := strings.Join(days, " "); got != tc.want {
			t.Errorf("%v from %s: got %q, want %q", tc.start, tc.now.Weekday(), got, tc.want)
		}
	}
}
