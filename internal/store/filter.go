package store

import (
	"strings"
	"time"
)

// SearchQuery filters cards on one board. Empty fields are ignored.
// Due is one of overdue, today, week (due within 7 days, including today), or none.
type SearchQuery struct {
	Q        string
	LabelID  string
	MemberID string
	Due      string
}

// CardMatches reports whether a card satisfies the query on the given local day.
// Archived cards are the caller's concern; this only applies text, label, member, and due rules.
func CardMatches(c CardSummary, q SearchQuery, today time.Time) bool {
	needle := strings.ToLower(strings.TrimSpace(q.Q))
	if needle != "" {
		hay := strings.ToLower(c.Title + "\n" + c.Description)
		if !strings.Contains(hay, needle) {
			return false
		}
	}
	if q.LabelID != "" {
		found := false
		for _, l := range c.Labels {
			if l.ID == q.LabelID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if q.MemberID != "" {
		found := false
		for _, id := range c.MemberIDs {
			if id == q.MemberID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	day := today.Format("2006-01-02")
	switch q.Due {
	case "", "any":
		return true
	case "overdue":
		return c.DueAt != "" && c.DueAt < day
	case "today":
		return c.DueAt == day
	case "week":
		end := today.AddDate(0, 0, 7).Format("2006-01-02")
		return c.DueAt != "" && c.DueAt >= day && c.DueAt <= end
	case "none":
		return c.DueAt == ""
	default:
		return false
	}
}

// ValidDue reports whether a due filter value is accepted.
func ValidDue(v string) bool {
	switch v {
	case "", "any", "overdue", "today", "week", "none":
		return true
	default:
		return false
	}
}
