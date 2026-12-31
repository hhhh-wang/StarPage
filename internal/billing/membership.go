package billing

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MembershipTerm freezes the purchased plan before checkout. The dates are assigned at settlement.
type MembershipTerm struct {
	SchemaVersion int                `json:"schemaVersion"`
	MonthlyPoints int64              `json:"monthlyPoints"`
	Period        string             `json:"period"`
	Level         int                `json:"level"`
	StartsAt      *time.Time         `json:"startsAt,omitempty"`
	ExpiresAt     *time.Time         `json:"expiresAt,omitempty"`
	GrantedMonths int                `json:"grantedMonths,omitempty"`
	Renewal       bool               `json:"renewal,omitempty"`
	PriorPeriods  []MembershipPeriod `json:"priorPeriods,omitempty"`
}

func (p Plan) GrantPoints() int64 {
	if p.MonthlyPoints != nil {
		return *p.MonthlyPoints
	}
	// 只恢复早期内置套餐的明确承诺，其他权益文案不作为计费数据。
	switch {
	case p.ID == PlanEnjoy && slices.Contains(p.Benefits, "每月 1200 积分"):
		return 1200
	case p.ID == PlanOmni && slices.Contains(p.Benefits, "每月 3600 积分"):
		return 3600
	default:
		return 0
	}
}

var monthlyBenefit = regexp.MustCompile(`^每月\s*[0-9]+\s*积分$`)

func (p *Plan) SetMonthlyPoints(points int64) error {
	if points < 0 || points > MaxAdminAmount {
		return errors.New("每月积分需在 0–1000000000 之间")
	}
	if points > 0 && (p.ID == PlanFree || p.ID == PlanEducation) {
		return errors.New("该套餐不支持个人会员积分")
	}
	benefits := make([]string, 0, len(p.Benefits)+1)
	if points > 0 {
		benefits = append(benefits, fmt.Sprintf("每月 %d 积分", points))
	}
	for _, benefit := range p.Benefits {
		if !monthlyBenefit.MatchString(benefit) {
			benefits = append(benefits, benefit)
		}
	}
	if len(benefits) > 30 {
		return errors.New("包含每月积分在内，套餐最多 30 条权益说明")
	}
	p.MonthlyPoints = &points
	p.Benefits = benefits
	return nil
}

func (p Plan) NewTerm() *MembershipTerm {
	return &MembershipTerm{SchemaVersion: 1, MonthlyPoints: p.GrantPoints(), Period: p.Period, Level: p.Level}
}

// 从原始生效日计算每个周年月。月末落在短月时取最后一天，下一月仍沿用原始日。
func membershipMonth(start time.Time, months int) time.Time {
	first := start.AddDate(0, 0, 1-start.Day()).AddDate(0, months, 0)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(start.Day(), last)-1)
}

var planPeriod = regexp.MustCompile(`^(?:按|每)?(?:([1-9][0-9]{0,6})\s*)?(天|日|周|星期|个月|月|季度|季|年)(?:付|卡|费|度)?$`)

// 套餐编辑、下单和排期使用同一套解释。天和周按自然日，月、季、年始终锚定生效日。
func periodLength(period string) (months, days int) {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "半年", "半年卡", "半年付", "按半年", "每半年":
		return 6, 0
	case "month", "monthly":
		return 1, 0
	case "quarter", "quarterly":
		return 3, 0
	case "year", "yearly", "annual":
		return 12, 0
	}
	parts := planPeriod.FindStringSubmatch(strings.TrimSpace(period))
	if parts == nil {
		return 0, 0
	}
	count := 1
	if parts[1] != "" {
		count, _ = strconv.Atoi(parts[1])
	}
	switch parts[2] {
	case "天", "日":
		return 0, count
	case "周", "星期":
		return 0, count * 7
	case "季", "季度":
		return count * 3, 0
	case "年":
		return count * 12, 0
	default:
		return count, 0
	}
}

func ValidPlanPeriod(period string) bool {
	months, days := periodLength(period)
	return (months > 0 || days > 0) && time.Now().UTC().AddDate(0, months, days).Year() <= 9999
}

func PlanExpiry(period string, from time.Time) time.Time {
	months, days := periodLength(period)
	if days > 0 {
		return from.AddDate(0, 0, days)
	}
	// 兼容旧订阅中未标明时长的月卡。
	return membershipMonth(from, max(1, months))
}

func (term *MembershipTerm) Schedule(start time.Time) {
	start = start.UTC()
	end := PlanExpiry(term.Period, start)
	term.StartsAt = &start
	term.ExpiresAt = &end
}

func (term *MembershipTerm) Active(at time.Time) bool {
	return term != nil && term.StartsAt != nil && term.ExpiresAt != nil &&
		!at.Before(*term.StartsAt) && at.Before(*term.ExpiresAt)
}

// 停机跨月后只发放仍在有效期内的一期，以月份序号保证重入不重复发放。
func (term *MembershipTerm) DueGrant(at time.Time) (month int, expires time.Time) {
	if !term.Active(at) || term.MonthlyPoints <= 0 {
		return 0, time.Time{}
	}
	at = at.UTC()
	start := term.StartsAt.UTC()
	month = 12*(at.Year()-start.Year()) + int(at.Month()-start.Month())
	if at.Before(membershipMonth(start, month)) {
		month--
	}
	month++
	if month <= term.GrantedMonths {
		return 0, time.Time{}
	}
	return month, term.GrantExpiry(month)
}

func (term *MembershipTerm) GrantExpiry(month int) time.Time {
	expires := membershipMonth(*term.StartsAt, month)
	if expires.After(*term.ExpiresAt) {
		return *term.ExpiresAt
	}
	return expires
}
