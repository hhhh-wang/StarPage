package billing

import "time"

func EditorPageLimit(level int) int {
	switch level {
	case 1:
		return 30
	case 2:
		return 80
	case 3, 4:
		return 200
	default:
		return 12
	}
}

type FreeQuota struct {
	DailyPoints     int64      `json:"dailyPoints"`
	GrantedToday    int64      `json:"grantedToday"`
	RemainingPoints int64      `json:"remainingPoints"`
	LastGrantedAt   *time.Time `json:"lastGrantedAt,omitempty"`
	NextGrantAt     time.Time  `json:"nextGrantAt"`
	Member          bool       `json:"member"`
	CanClaim        bool       `json:"canClaim"`
}

func BuildFreeQuota(member bool, last, now time.Time) *FreeQuota {
	now, last = now.UTC(), last.UTC()
	const dailyPoints int64 = 20
	sameDay := !last.IsZero() && last.Format("2006-01-02") == now.Format("2006-01-02")
	granted := int64(0)
	if sameDay {
		granted = dailyPoints
	}
	result := &FreeQuota{DailyPoints: dailyPoints, GrantedToday: granted, RemainingPoints: dailyPoints - granted, NextGrantAt: time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC), Member: member, CanClaim: !member && !sameDay && !last.After(now)}
	if !last.IsZero() {
		result.LastGrantedAt = &last
	}
	return result
}
