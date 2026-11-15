package app

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type institutionScopeReviewRepository struct {
	education.Repository
	education.InstitutionCommands
	review func(context.Context, identity.Actor, string, education.InstitutionReviewInput) (*education.AssignmentSubmission, error)
}

func (p *institutionScopeReviewRepository) ReviewInstitutionSubmission(ctx context.Context, actor identity.Actor, id string, input education.InstitutionReviewInput) (*education.AssignmentSubmission, error) {
	return p.review(ctx, actor, id, input)
}

func TestInstitutionScopeTeacherFrozenReviewRequiresCurrentClassAssignment(t *testing.T) {
	service, _ := orgConsoleFixture(t)
	ctx := context.Background()
	class, member := service.classes["class-test"], service.orgMembers["teacher-member"]
	class.TeacherID = "teacher-test"
	member.ClassIDs = []string{class.ID}
	completed := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	submission := &education.AssignmentSubmission{ID: "scope-original-submission", AssignmentID: "assignment-test", OrganizationID: "org-test", ClassID: class.ID, StudentID: "owner-test", StudentName: "隔离学生", Content: "学生原提交正文", Status: "submitted", SubmittedAt: completed}
	service.assignmentSubmissions[submission.ID] = submission
	service.mu.Lock()
	tokens, issueErr := service.issuePrincipalSessionLocked(identity.PrincipalOrgUser, "teacher-test", identity.RoleTeacher, "org-test", 0, sessionMeta{})
	service.mu.Unlock()
	if issueErr != nil {
		t.Fatal("无法准备当前教师登记会话")
	}
	actor, err := service.VerifyOrgTokenContext(ctx, tokens.AccessToken)
	if err != nil || actor.UserID != "teacher-test" || actor.Role != identity.RoleTeacher {
		t.Fatal("当前任课教师主体不可用")
	}
	previousReview := ""
	input := ReviewSubmissionInput{Score: 42, Feedback: "教师原点评", ExpectedSubmittedAt: &completed, ExpectedReviewedAt: &previousReview, RequestKey: orgTestSecret(t)}
	original, err := service.ReviewAssignmentSubmissionContext(ctx, actor, submission.ID, input)
	if err != nil || original == nil || original.ReviewedAt == nil {
		t.Fatal("合法任课教师原点评没有成功冻结")
	}
	beforeAudits, beforeNotifications := len(service.audits), len(service.notifications)
	replayed, err := service.ReviewAssignmentSubmissionContext(ctx, actor, submission.ID, input)
	if err != nil || !reflect.DeepEqual(replayed, original) || len(service.audits) != beforeAudits || len(service.notifications) != beforeNotifications {
		t.Fatal("合法任课教师重放原点评没有返回冻结结果")
	}
	service.mu.Lock()
	member.ClassIDs, class.TeacherID = nil, ""
	service.mu.Unlock()
	currentActor, err := service.VerifyOrgTokenContext(ctx, tokens.AccessToken)
	if err != nil || currentActor.UserID != actor.UserID || currentActor.TokenID != actor.TokenID {
		t.Fatal("取消任课关联不应伪造成教师登录会话失效")
	}
	beforeSubmission, beforeRevision := copyValue(*submission), service.stateRev
	result, err := service.ReviewAssignmentSubmissionContext(ctx, currentActor, submission.ID, input)
	var rejection *apperr.Error
	if !errors.As(err, &rejection) || rejection.Status != 403 || result != nil {
		t.Fatal("原点评请求绕过已取消的当前任课范围")
	}
	if !reflect.DeepEqual(beforeSubmission, *submission) || len(service.audits) != beforeAudits || len(service.notifications) != beforeNotifications || service.stateRev != beforeRevision {
		t.Fatal("原点评任课拒绝产生了部分提交、审计或通知")
	}
}

func TestInstitutionScopeRepositoryFailuresDoNotExposePartialResultsOrConsumeCachedInput(t *testing.T) {
	t.Run("review_command", func(t *testing.T) {
		service, actor := orgConsoleFixture(t)
		canary, requestID := orgTestSecret(t), orgTestSecret(t)
		ctx := context.WithValue(context.Background(), institutionMemberRequestContextKey{}, requestID)
		actor.RequestID = requestID
		calls := 0
		service.educationStore = &institutionScopeReviewRepository{review: func(current context.Context, currentActor identity.Actor, id string, input education.InstitutionReviewInput) (*education.AssignmentSubmission, error) {
			calls++
			if current != ctx || currentActor != actor || id != "scope-private-submission" || input.Feedback != canary {
				t.Error("机构命令没有收到当次上下文、目标与私有输入")
			}
			return &education.AssignmentSubmission{ID: id, Content: canary}, errors.New("isolated institution repository read failure " + canary)
		}}
		beforeMembers, beforeSubmissions, beforeAudits := copyValue(service.orgMembers), copyValue(service.assignmentSubmissions), len(service.audits)
		result, err := service.ReviewAssignmentSubmissionContext(ctx, actor, "scope-private-submission", ReviewSubmissionInput{Score: 42, Feedback: canary, RequestKey: orgTestSecret(t)})
		var failure *apperr.Error
		if result != nil || !errors.As(err, &failure) || failure.Status != 503 || strings.Contains(failure.Message, canary) || calls != 1 {
			t.Fatal("机构仓储失败泄漏了部分结果或私有输入")
		}
		if !reflect.DeepEqual(beforeMembers, service.orgMembers) || !reflect.DeepEqual(beforeSubmissions, service.assignmentSubmissions) || len(service.audits) != beforeAudits || service.dirty {
			t.Fatal("机构仓储失败改用缓存继续执行点评")
		}
	})

	t.Run("original_result_read", func(t *testing.T) {
		service, actor := orgConsoleFixture(t)
		canary := orgTestSecret(t)
		service.identityStore = &institutionMemberRepositoryProbe{call: func(context.Context, identity.Actor, string, string, any) (*identity.MemberProfile, error) {
			return &identity.MemberProfile{Member: identity.OrgMember{ID: "partial-private-member", GuardianName: canary}}, errors.New("isolated original result read failure " + canary)
		}}
		result, err := service.OrgMemberCommandResultContext(context.Background(), actor, orgTestSecret(t))
		var failure *apperr.Error
		if result != nil || !errors.As(err, &failure) || failure.Status != 503 || strings.Contains(failure.Message, canary) {
			t.Fatal("机构原结果读取失败仍返回部分个人资料")
		}
	})

	t.Run("state_read_before_request", func(t *testing.T) {
		service, actor := orgConsoleFixture(t)
		canary := orgTestSecret(t)
		snapshot := &commandSnapshotFixture{stateRefreshFixture: stateRefreshFixture{payload: committedStateBody(t, service), checkErr: errors.New("isolated state read failure " + canary)}}
		service.stateStore = snapshot
		calls, prepared := 0, false
		service.educationStore = &institutionScopeReviewRepository{review: func(context.Context, identity.Actor, string, education.InstitutionReviewInput) (*education.AssignmentSubmission, error) {
			calls++
			return &education.AssignmentSubmission{Content: canary}, nil
		}}
		beforeMembers, beforeSubmissions, beforeAudits := copyValue(service.orgMembers), copyValue(service.assignmentSubmissions), len(service.audits)
		err := service.runStateStepContext(context.Background(), func(ctx context.Context) error {
			prepared = true
			_, err := service.ReviewAssignmentSubmissionContext(ctx, actor, "not-read-submission", ReviewSubmissionInput{Score: 42, Feedback: canary, RequestKey: orgTestSecret(t)})
			return err
		})
		var failure *apperr.Error
		if !errors.As(err, &failure) || failure.Status != 503 || prepared || calls != 0 || snapshot.saves != 0 || strings.Contains(failure.Message, canary) {
			t.Fatal("状态读取失败仍准备缓存输入、调用命令或返回私有错误")
		}
		if !reflect.DeepEqual(beforeMembers, service.orgMembers) || !reflect.DeepEqual(beforeSubmissions, service.assignmentSubmissions) || len(service.audits) != beforeAudits {
			t.Fatal("状态读取失败仍推进了机构缓存候选")
		}
	})
}
