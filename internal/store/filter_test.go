package store

import (
	"testing"
	"time"
)

func TestCardMatches(t *testing.T) {
	today := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	card := CardSummary{
		Title:       "Turn 4140 shaft",
		Description: "OD 2.50 inch, leave grind stock",
		DueAt:       "2026-12-06",
		Labels:      []Label{{ID: "lab-rush", Name: "Rush", Color: "red"}},
		MemberIDs:   []string{"u-david"},
	}
	cases := []struct {
		name string
		q    SearchQuery
		card CardSummary
		want bool
	}{
		{"text in title", SearchQuery{Q: "4140"}, card, true},
		{"text in description", SearchQuery{Q: "grind"}, card, true},
		{"text miss", SearchQuery{Q: "aluminum"}, card, false},
		{"case insensitive", SearchQuery{Q: "SHAFT"}, card, true},
		{"label hit", SearchQuery{LabelID: "lab-rush"}, card, true},
		{"label miss", SearchQuery{LabelID: "lab-ship"}, card, false},
		{"member hit", SearchQuery{MemberID: "u-david"}, card, true},
		{"member miss", SearchQuery{MemberID: "u-ana"}, card, false},
		{"overdue", SearchQuery{Due: "overdue"}, card, true},
		{"today miss", SearchQuery{Due: "today"}, card, false},
		{"none miss", SearchQuery{Due: "none"}, card, false},
		{"combined and", SearchQuery{Q: "shaft", LabelID: "lab-rush", MemberID: "u-david", Due: "overdue"}, card, true},
		{"combined fails", SearchQuery{Q: "shaft", Due: "today"}, card, false},
	}
	dueToday := card
	dueToday.DueAt = "2026-12-07"
	cases = append(cases,
		struct {
			name string
			q    SearchQuery
			card CardSummary
			want bool
		}{"today hit", SearchQuery{Due: "today"}, dueToday, true},
		struct {
			name string
			q    SearchQuery
			card CardSummary
			want bool
		}{"week includes today", SearchQuery{Due: "week"}, dueToday, true},
	)
	week := card
	week.DueAt = "2026-12-14"
	cases = append(cases, struct {
		name string
		q    SearchQuery
		card CardSummary
		want bool
	}{"week boundary", SearchQuery{Due: "week"}, week, true})
	later := card
	later.DueAt = "2026-12-15"
	cases = append(cases, struct {
		name string
		q    SearchQuery
		card CardSummary
		want bool
	}{"outside week", SearchQuery{Due: "week"}, later, false})
	none := card
	none.DueAt = ""
	cases = append(cases, struct {
		name string
		q    SearchQuery
		card CardSummary
		want bool
	}{"no date", SearchQuery{Due: "none"}, none, true})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CardMatches(tc.card, tc.q, today); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	if ValidDue("tomorrow") {
		t.Fatal("tomorrow is not a due filter")
	}
	if !ValidDue("week") || !ValidDue("") {
		t.Fatal("expected known due filters")
	}
}
