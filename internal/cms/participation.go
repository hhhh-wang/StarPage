package cms

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type SignupInput struct {
	Name    string `json:"name"`
	School  string `json:"school"`
	Contact string `json:"contact"`
	Phone   string `json:"phone"`
	Note    string `json:"note"`
}

func NormalizeSignup(input SignupInput) (SignupInput, error) {
	input.Name, input.School, input.Contact = strings.TrimSpace(input.Name), strings.TrimSpace(input.School), strings.TrimSpace(input.Contact)
	input.Phone, input.Note = strings.TrimSpace(input.Phone), strings.TrimSpace(input.Note)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 30 {
		return SignupInput{}, errors.New("请填写 1-30 个字符的报名人姓名")
	}
	if len(input.Phone) != 11 || input.Phone[0] != '1' || strings.Trim(input.Phone, "0123456789") != "" {
		return SignupInput{}, errors.New("请填写有效的联系电话")
	}
	if utf8.RuneCountInString(input.School) > 80 || utf8.RuneCountInString(input.Contact) > 80 || utf8.RuneCountInString(input.Note) > 300 {
		return SignupInput{}, errors.New("学校和联系备注最多 80 个字符，报名备注最多 300 个字符")
	}
	if input.Contact == "" {
		input.Contact = input.Name
	}
	return input, nil
}

type SubmissionInput struct {
	WorkID            string  `json:"workId"`
	PublicationID     string  `json:"publicationId"`
	Note              string  `json:"note"`
	ExpectedUpdatedAt *string `json:"expectedUpdatedAt,omitempty"`
}

var ErrSubmissionConflict = errors.New("参赛记录已经更新，请查询当前记录后核对再提交")

func PrepareSubmission(current *ActivitySubmission, input SubmissionInput, publicationID, workID, title, cover string, now time.Time) (ActivitySubmission, bool, error) {
	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(note) > 300 {
		return ActivitySubmission{}, false, errors.New("创作说明不能超过 300 个字符")
	}
	if current != nil && current.PublicationID == publicationID && current.WorkID == workID && current.Note == note {
		return *current, false, nil
	}
	if input.ExpectedUpdatedAt != nil {
		expected := strings.TrimSpace(*input.ExpectedUpdatedAt)
		if expected == "" {
			if current != nil {
				return ActivitySubmission{}, false, ErrSubmissionConflict
			}
		} else {
			at, err := time.Parse(time.RFC3339Nano, expected)
			if err != nil {
				return ActivitySubmission{}, false, errors.New("原参赛记录时间格式无效")
			}
			if current == nil || !timestamp.Matches(at, current.UpdatedAt) {
				return ActivitySubmission{}, false, ErrSubmissionConflict
			}
		}
	}
	next := ActivitySubmission{}
	if current != nil {
		next = *current
	}
	now = timestamp.Next(next.UpdatedAt, now)
	next.PublicationID, next.WorkID, next.Title, next.CoverURL = publicationID, workID, title, cover
	next.Note, next.Status, next.UpdatedAt = note, "pending", now
	next.ReviewNote = ""
	next.Scores, next.AverageScore, next.JudgeCount = nil, 0, 0
	return next, true, nil
}

func NextSubmissionTime(previous, now time.Time) time.Time {
	return timestamp.Next(previous, now)
}

func PrepareActivity(current Activity, input Activity) (Activity, error) {
	next := current
	next.Title = strings.TrimSpace(input.Title)
	if next.Title == "" || utf8.RuneCountInString(next.Title) > 120 {
		return Activity{}, errors.New("活动标题需为 1-120 个字符")
	}
	next.Status = strings.TrimSpace(input.Status)
	if next.Status == "" {
		next.Status = "draft"
	}
	if next.Status != "draft" && next.Status != "published" && next.Status != "archived" {
		return Activity{}, errors.New("活动状态需为 draft、published 或 archived")
	}
	if !input.StartAt.IsZero() {
		next.StartAt = input.StartAt
	}
	if !input.EndAt.IsZero() {
		next.EndAt = input.EndAt
	}
	if next.StartAt.IsZero() || !next.EndAt.After(next.StartAt) {
		return Activity{}, errors.New("活动结束时间必须晚于开始时间")
	}
	if input.Capacity < 0 {
		return Activity{}, errors.New("活动名额不能为负数，0 表示不限")
	}
	if input.Capacity > 0 && input.Capacity < current.SignupCount {
		return Activity{}, errors.New("活动名额不能低于当前占用人数")
	}
	if utf8.RuneCountInString(strings.TrimSpace(input.JudgingCriteria)) > 1000 {
		return Activity{}, errors.New("评审规则不能超过 1000 个字符")
	}
	next.CoverURL, next.Level, next.Kind = input.CoverURL, input.Level, input.Kind
	next.Summary, next.Content, next.Location = input.Summary, input.Content, input.Location
	next.Capacity, next.Featured, next.AllowSubmissions = input.Capacity, input.Featured, input.AllowSubmissions
	next.JudgingCriteria = strings.TrimSpace(input.JudgingCriteria)
	return next, nil
}
