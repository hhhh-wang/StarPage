package database

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ admin.StatisticsRepository = (*StateStore)(nil)
var _ orgadmin.StatisticsRepository = (*StateStore)(nil)

func statisticsScope(ctx context.Context, tx pgx.Tx, scope string, subjects []string) error {
	body, err := json.Marshal(subjects)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.statistics_scope',$1,true),set_config('app.statistics_subjects',$2,true)`, scope, string(body))
	return err
}

func loadStatisticsInput(ctx context.Context, tx pgx.Tx, financial, events bool) (admin.StatisticsInput, error) {
	result := admin.StatisticsInput{}
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&result.Now); err != nil {
		return result, err
	}
	var err error
	result.Users, err = queryDomainRows[admin.UserFact](ctx, tx, `SELECT jsonb_build_object('id',id,'created_at',created_at,'deleted',deleted_at IS NOT NULL,'source_timestamps',source_timestamps) FROM users`, nil)
	if err != nil {
		return result, err
	}
	result.Works, err = queryDomainRows[admin.WorkFact](ctx, tx, `SELECT jsonb_build_object('id',w.id,'owner_id',w.owner_id,'created_at',w.created_at,'deleted',w.deleted_at IS NOT NULL,'published',EXISTS(SELECT 1 FROM publications p WHERE p.work_id=w.id AND p.author_id=w.owner_id AND p.status='published' AND NOT p.work_deleted),'source_timestamps',w.source_timestamps) FROM works w`, nil)
	if err != nil {
		return result, err
	}
	result.Jobs, err = queryDomainRows[admin.JobFact](ctx, tx, `SELECT jsonb_build_object('id',id,'owner_id',owner_id,'capability',capability,'provider',provider_key,'status',status,'cost',cost_points,'cost_micros',upstream_cost_micros,'created_at',created_at,'started_at',started_at,'completed_at',completed_at,'deleted',deleted_at IS NOT NULL,'source_timestamps',source_timestamps) FROM generation_jobs`, nil)
	if err != nil {
		return result, err
	}
	if financial {
		result.Orders, err = queryDomainRows[admin.OrderFact](ctx, tx, `SELECT jsonb_build_object('user_id',user_id,'status',status,'amount_cents',amount_cents,'created_at',created_at,'paid_at',paid_at,'source_timestamps',source_timestamps) FROM orders`, nil)
		if err != nil {
			return result, err
		}
		result.Ledger, err = queryDomainRows[billing.LedgerEntry](ctx, tx, `SELECT to_jsonb(l) FROM point_ledger l ORDER BY ledger_order NULLS LAST,created_at,id`, nil)
		if err != nil {
			return result, err
		}
	}
	if events {
		result.Events, err = queryDomainRows[admin.UserEvent](ctx, tx, `SELECT to_jsonb(e) FROM user_activity_events e WHERE occurred_at>=$1 AND occurred_at<=$2 ORDER BY occurred_at,id`, nil, result.Now.AddDate(0, 0, -15), result.Now)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

func (s *StateStore) LoadAdminDashboard(ctx context.Context, actor identity.Actor) (map[string]any, error) {
	var result map[string]any
	err := s.readPlatform(ctx, actor, "operations", "dashboard.view", func(tx pgx.Tx, principal identity.Admin) error {
		if err := statisticsScope(ctx, tx, "platform", nil); err != nil {
			return err
		}
		can := func(permission string) bool { return identity.HasAdminPermission(principal.Role, permission) }
		input, err := loadStatisticsInput(ctx, tx, can("billing.read"), false)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM publication_reviews WHERE status='pending' AND submitted_at<=$1`, input.Now).Scan(&input.PendingReviews); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM reports WHERE status IN ('pending','processing') AND created_at<=$1`, input.Now).Scan(&input.OpenReports); err != nil {
			return err
		}
		if can("audit.read") {
			input.RecentAudits, err = queryDomainRows[admin.AuditLog](ctx, tx, `SELECT jsonb_build_object('id',id,'actor_name',actor_name,'actor_type',actor_type,'action',action,'resource_type',resource_type,'summary',summary,'created_at',created_at,'source_timestamps',source_timestamps) FROM audit_logs WHERE created_at<=$1 ORDER BY created_at DESC,id LIMIT 8`, nil, input.Now)
			if err != nil {
				return err
			}
		}
		dashboard, err := admin.BuildDashboard(input)
		if err != nil {
			return err
		}
		result = admin.DashboardView(dashboard, can)
		return nil
	})
	return result, err
}

func (s *StateStore) LoadAdminAnalytics(ctx context.Context, actor identity.Actor) (*admin.AnalyticsReport, error) {
	var result *admin.AnalyticsReport
	err := s.readPlatform(ctx, actor, "operations", "billing.read", func(tx pgx.Tx, _ identity.Admin) error {
		if err := statisticsScope(ctx, tx, "platform", nil); err != nil {
			return err
		}
		input, err := loadStatisticsInput(ctx, tx, true, true)
		if err != nil {
			return err
		}
		result, err = admin.BuildAnalytics(input)
		return err
	})
	return result, err
}

func loadLearningData(ctx context.Context, tx pgx.Tx, organizationID string, subjects []string) (admin.LearningInput, error) {
	result := admin.LearningInput{Organizations: map[string]*identity.Organization{}, Users: map[string]*identity.User{}, Members: map[string]*identity.OrgMember{}, Classes: map[string]*education.ClassGroup{}, Courses: map[string]*education.Course{}, Works: map[string]*content.Work{}, PublicWorks: map[string]bool{}, Assignments: map[string]*education.Assignment{}, Submissions: map[string]*education.AssignmentSubmission{}, Completed: map[string]map[string]map[string]time.Time{}}
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&result.Now); err != nil {
		return result, err
	}
	organizations, err := queryDomainRows[identity.Organization](ctx, tx, `SELECT `+identityOrganizationJSON+` FROM organizations WHERE ($1='' OR id=$1) AND status='active'`, nil, organizationID)
	if err != nil {
		return result, err
	}
	for i := range organizations {
		value := organizations[i]
		result.Organizations[value.ID] = &value
	}
	users, err := queryDomainRows[identity.User](ctx, tx, `SELECT jsonb_build_object('id',id,'nickname',nickname,'role',role,'status',status,'organization_id',organization_id,'created_at',created_at,'updated_at',updated_at,'last_login_at',last_login_at,'source_timestamps',source_timestamps) FROM users WHERE deleted_at IS NULL AND status='active' AND role IN ('teacher','student') AND ($1='' OR organization_id=$1) AND ($2::text[] IS NULL OR id=ANY($2))`, nil, organizationID, subjects)
	if err != nil {
		return result, err
	}
	for i := range users {
		value := users[i]
		result.Users[value.ID] = &value
	}
	members, err := queryDomainRows[identity.OrgMember](ctx, tx, `SELECT jsonb_build_object('id',m.id,'organization_id',m.organization_id,'user_id',m.user_id,'role',m.role,'status',m.status,'classIds',COALESCE((SELECT jsonb_agg(mc.class_id ORDER BY mc.class_id) FROM org_member_classes mc WHERE mc.member_id=m.id AND mc.organization_id=m.organization_id),'[]'::jsonb)) FROM org_members m WHERE m.status='active' AND ($1='' OR m.organization_id=$1) AND ($2::text[] IS NULL OR m.user_id=ANY($2))`, nil, organizationID, subjects)
	if err != nil {
		return result, err
	}
	for i := range members {
		value := members[i]
		result.Members[value.ID] = &value
	}
	classes, err := queryDomainRows[education.ClassGroup](ctx, tx, `SELECT to_jsonb(c)||jsonb_build_object('courseIds',COALESCE((SELECT jsonb_agg(cc.course_id ORDER BY cc.course_id) FROM class_courses cc WHERE cc.class_id=c.id),'[]'::jsonb)) FROM classes c WHERE ($1='' OR organization_id=$1)`, nil, organizationID)
	if err != nil {
		return result, err
	}
	for i := range classes {
		value := classes[i]
		result.Classes[value.ID] = &value
	}
	courses, err := loadEducationCourses(ctx, tx, `($1='' OR organization_id=$1 OR organization_id IS NULL AND status='published')`, organizationID)
	if err != nil {
		return result, err
	}
	for i := range courses {
		value := courses[i]
		result.Courses[value.ID] = &value
	}
	works, err := queryDomainRows[content.Work](ctx, tx, `SELECT to_jsonb(w)||jsonb_build_object('owner_name',u.nickname) FROM works w JOIN users u ON u.id=w.owner_id WHERE w.deleted_at IS NULL AND u.deleted_at IS NULL AND u.status='active' AND ($1='' OR u.organization_id=$1) AND ($2::text[] IS NULL OR w.owner_id=ANY($2))`, map[string]string{"subtitle": "subtitle", "export_count": "exportCount"}, organizationID, subjects)
	if err != nil {
		return result, err
	}
	for i := range works {
		value := works[i]
		result.Works[value.ID] = &value
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT p.work_id FROM publications p JOIN works w ON w.id=p.work_id AND w.owner_id=p.author_id WHERE p.status='published' AND NOT p.work_deleted AND w.deleted_at IS NULL AND ($1::text[] IS NULL OR p.author_id=ANY($1))`, subjects)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return result, err
		}
		result.PublicWorks[id] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	assignments, err := queryDomainRows[education.Assignment](ctx, tx, `SELECT to_jsonb(a) FROM assignments a WHERE ($1='' OR organization_id=$1)`, nil, organizationID)
	if err != nil {
		return result, err
	}
	for i := range assignments {
		value := assignments[i]
		result.Assignments[value.ID] = &value
	}
	submissions, err := queryDomainRows[education.AssignmentSubmission](ctx, tx, `SELECT to_jsonb(s) FROM submissions s WHERE ($1='' OR organization_id=$1) AND ($2::text[] IS NULL OR student_id=ANY($2))`, educationSubmissionRenames, organizationID, subjects)
	if err != nil {
		return result, err
	}
	for i := range submissions {
		value := submissions[i]
		result.Submissions[value.ID] = &value
	}
	progress, err := queryDomainRows[education.ProgressRecord](ctx, tx, `SELECT to_jsonb(p) FROM course_lesson_progress p JOIN users u ON u.id=p.user_id WHERE ($1='' OR u.organization_id=$1) AND ($2::text[] IS NULL OR p.user_id=ANY($2))`, nil, organizationID, subjects)
	if err != nil {
		return result, err
	}
	for _, value := range progress {
		if result.Completed[value.UserID] == nil {
			result.Completed[value.UserID] = map[string]map[string]time.Time{}
		}
		if result.Completed[value.UserID][value.CourseID] == nil {
			result.Completed[value.UserID][value.CourseID] = map[string]time.Time{}
		}
		result.Completed[value.UserID][value.CourseID][value.LessonID] = value.CompletedAt
	}
	return result, nil
}

func (s *StateStore) LoadAdminLearning(ctx context.Context, actor identity.Actor, permission string) (*admin.LearningAnalytics, error) {
	if permission != "courses.read" && permission != "courses.export" {
		return nil, apperr.Forbidden("学情读取权限无效")
	}
	var result admin.LearningAnalytics
	err := s.readPlatform(ctx, actor, "education", permission, func(tx pgx.Tx, principal identity.Admin) error {
		if err := statisticsScope(ctx, tx, "platform", nil); err != nil {
			return err
		}
		input, err := loadLearningData(ctx, tx, "", nil)
		if err != nil {
			return err
		}
		result = admin.BuildLearning(input)
		actor.Role, actor.DisplayName = principal.Role, principal.DisplayName
		result.Actor = actor
		return nil
	})
	return &result, err
}

func (s *StateStore) LoadOrgOverview(ctx context.Context, actor identity.Actor, permission string) (*orgadmin.LearningReport, error) {
	if permission != "dashboard.read" && permission != "learning.export" {
		return nil, apperr.Forbidden("机构概览权限无效")
	}
	result := &orgadmin.LearningReport{Balances: map[string]int64{}}
	err := s.readSchool(ctx, actor, permission, func(tx pgx.Tx, organization identity.Organization, principal identity.OrgAdmin, member *identity.OrgMember) error {
		subjects, err := loadSchoolSubjects(ctx, tx, actor, member)
		if err != nil {
			return err
		}
		if err := statisticsScope(ctx, tx, "organization", subjects); err != nil {
			return err
		}
		input, err := loadLearningData(ctx, tx, actor.OrganizationID, subjects)
		if err != nil {
			return err
		}
		actor.Role, actor.DisplayName = principal.Role, principal.DisplayName
		result.Actor = actor
		result.Overview = orgadmin.BuildOverview(orgadmin.OverviewInput{Organization: organization, Actor: actor, Users: input.Users, Members: input.Members, Classes: input.Classes, Courses: input.Courses, Works: input.Works, PublicWorks: input.PublicWorks, Assignments: input.Assignments, Submissions: input.Submissions, Completed: input.Completed, Now: input.Now})
		if permission == "learning.export" {
			accounts, err := queryDomainRows[billing.Account](ctx, tx, `SELECT to_jsonb(a) FROM point_accounts a WHERE user_id=ANY($1::text[])`, nil, subjects)
			if err != nil {
				return err
			}
			for _, account := range accounts {
				result.Balances[account.UserID] = account.Balance
			}
		}
		return nil
	})
	return result, err
}
