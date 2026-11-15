package billing

import (
	"errors"
	"math"
	"sort"
)

type LedgerPage struct {
	Account  Account       `json:"account"`
	Items    []LedgerEntry `json:"items"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
}

type InviteSummary struct {
	Code       string   `json:"code"`
	Link       string   `json:"link"`
	Invitees   []Invite `json:"invitees"`
	Total      int      `json:"total"`
	Earned     int64    `json:"earned"`
	RewardRule string   `json:"rewardRule"`
}

func SortInvites(rows []Invite) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		return a.CreatedAt.After(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID < b.ID
	})
}

func InviteRewards(rows []Invite) (int64, error) {
	var total int64
	for _, row := range rows {
		if row.Status != "accepted" {
			continue
		}
		if row.Reward > 0 && total > math.MaxInt64-row.Reward || row.Reward < 0 && total < math.MinInt64-row.Reward {
			return 0, errors.New("invite reward total is out of range")
		}
		total += row.Reward
	}
	return total, nil
}
