package database

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func TestInstitutionExhibitionCompatibilitySaveCannotCreateSQLlessExhibition(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatal(err)
	}
	exhibitions := map[string]json.RawMessage{}
	if raw := body["orgExhibitions"]; len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &exhibitions); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().UTC()
	exhibition, err := json.Marshal(education.OrgExhibition{
		ID: "snapshot-only-exhibition", OrganizationID: "org-a", Title: "不能绕过直接命令",
		WorkIDs: []string{"student-work"}, StartAt: at, EndAt: at.Add(time.Hour),
		Status: "draft", CreatedBy: "org-admin", CreatedAt: at, UpdatedAt: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	exhibitions["snapshot-only-exhibition"] = exhibition
	if body["orgExhibitions"], err = json.Marshal(exhibitions); err != nil {
		t.Fatal(err)
	}
	altered, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	before := institutionCommandRows(t, connection)
	if err := store.Save(ctx, version, altered); err == nil || !strings.Contains(err.Error(), "direct command projection") {
		t.Fatal("兼容全站快照绕过了展映直接命令边界", err)
	}
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("被拒绝的展映兼容保存留下了部分业务或投影变更")
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM org_exhibitions WHERE id='snapshot-only-exhibition'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("兼容快照新增了没有 SQL 参照的展映", count, err)
	}
}

func TestInstitutionExhibitionDirectTransactionReplayDeleteAndRecovery(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	input := education.InstitutionExhibitionInput{
		Title: "班级原创展映", Description: "原展映说明", WorkIDs: []string{"student-work"},
		Status: "draft", Sort: 3, RequestKey: "original-exhibition-create",
	}
	created, err := store.UpsertInstitutionExhibition(ctx, actor, "", input)
	if err != nil || created == nil || created.Exhibition == nil || created.Exhibition.ID == "" || created.Exhibition.OrganizationID != "org-a" || !reflect.DeepEqual(created.Exhibition.WorkIDs, input.WorkIDs) || created.Kind != "exhibition.create" {
		t.Fatal("展映、作品关系和强类型回执未在直接事务中创建", created, err)
	}
	before := institutionCommandRows(t, connection)
	replayed, err := store.UpsertInstitutionExhibition(ctx, actor, "", input)
	if err != nil || !reflect.DeepEqual(created, replayed) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("展映原请求重复创建、改写回执或留下额外写入", replayed, err)
	}

	updatedInput := input
	updatedInput.Title = "班级原创展映第二版"
	updatedInput.Status = "published"
	updatedInput.ExpectedUpdatedAt = &created.Exhibition.UpdatedAt
	updatedInput.RequestKey = "original-exhibition-update"
	updated, err := store.UpsertInstitutionExhibition(ctx, actor, created.Exhibition.ID, updatedInput)
	if err != nil || updated == nil || updated.Exhibition == nil || updated.Exhibition.Title != updatedInput.Title || !updated.Exhibition.CreatedAt.Equal(created.Exhibition.CreatedAt) {
		t.Fatal("展映更新丢失原身份或创建时间", updated, err)
	}
	recovered, err := store.LoadInstitutionExhibitionCommand(ctx, actor, updatedInput.RequestKey)
	if err != nil || !reflect.DeepEqual(updated, recovered) {
		t.Fatal("展映恢复端点没有返回冻结的强类型更新结果", recovered, err)
	}
	changed := updatedInput
	changed.Title = "同键异输入"
	before = institutionCommandRows(t, connection)
	_, err = store.UpsertInstitutionExhibition(ctx, actor, created.Exhibition.ID, changed)
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("同键异输入留下展映或回执变更")
	}

	deleteInput := education.InstitutionExhibitionDeleteInput{RequestKey: "original-exhibition-delete", ExpectedUpdatedAt: &updated.Exhibition.UpdatedAt}
	deleted, err := store.DeleteInstitutionExhibition(ctx, actor, created.Exhibition.ID, deleteInput)
	if err != nil || deleted == nil || deleted.Kind != "exhibition.delete" || !deleted.Deleted || deleted.ExhibitionID != created.Exhibition.ID {
		t.Fatal("展映删除没有返回强类型冻结回执", deleted, err)
	}
	before = institutionCommandRows(t, connection)
	deleteReplay, err := store.DeleteInstitutionExhibition(ctx, actor, created.Exhibition.ID, deleteInput)
	if err != nil || !reflect.DeepEqual(deleted, deleteReplay) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("展映删除原请求重复删除或生成额外审计", deleteReplay, err)
	}

	before = institutionCommandRows(t, connection)
	_, err = store.UpsertInstitutionExhibition(ctx, actor, "", education.InstitutionExhibitionInput{
		Title: "不能部分创建的展映", WorkIDs: []string{"missing-or-foreign-work"}, Status: "draft", RequestKey: "invalid-exhibition-create",
	})
	requireCommandBusinessError(t, err, 400)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("非法作品选择留下了展映、素材关系、审计或回执")
	}
	_, err = store.UpsertInstitutionExhibition(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-b", TokenID: "org-session-access"}, "", education.InstitutionExhibitionInput{
		Title: "跨租户展映", WorkIDs: []string{"student-work"}, Status: "draft", RequestKey: "cross-tenant-exhibition",
	})
	requireCommandBusinessError(t, err, 403)

	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access"}
	_, err = store.LoadInstitutionExhibitionCommand(ctx, teacher, updatedInput.RequestKey)
	requireCommandBusinessError(t, err, 403)
}

func TestInstitutionQuotaDirectTransactionsTeacherDebitAndLegacyRecovery(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `UPDATE organizations SET quota_points=1000,used_points=10 WHERE id='org-a'`); err != nil {
		t.Fatal(err)
	}
	admin := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	studentInput := billing.OrgAllocatePointsInput{UserID: "student", Points: 120, Reason: "校级原创课程奖励", RequestKey: "original-org-quota"}
	adminResult, err := store.AllocateOrgPoints(ctx, admin, studentInput)
	if err != nil || adminResult == nil || adminResult.Quota.Scope != "organization" || adminResult.Quota.UsedPoints != 130 || adminResult.Quota.Remaining != 870 || adminResult.Receipt.MemberBalanceAfter == nil || *adminResult.Receipt.MemberBalanceAfter != 243 || adminResult.Receipt.UsedPointsAfter == nil || *adminResult.Receipt.UsedPointsAfter != 130 {
		t.Fatal("管理员积分分配没有一次提交机构池、成员账户和冻结回执", adminResult, err)
	}
	var balance, held int64
	var ledgerRows int
	if err := connection.QueryRow(ctx, `SELECT a.balance,a.held,(SELECT count(*) FROM point_ledger WHERE user_id='student') FROM point_accounts a WHERE a.user_id='student'`).Scan(&balance, &held, &ledgerRows); err != nil || balance != 243 || held != 0 || ledgerRows != 1 {
		t.Fatal("管理员积分分配目标账户或账本不正确", balance, held, ledgerRows, err)
	}
	before := institutionCommandRows(t, connection)
	if _, err := connection.Exec(ctx, `UPDATE point_ledger SET amount=amount+1 WHERE user_id='student'`); err == nil {
		t.Fatal("已提交积分账本允许直接更新")
	}
	if _, err := connection.Exec(ctx, `DELETE FROM point_ledger WHERE user_id='student'`); err == nil {
		t.Fatal("已提交积分账本允许直接删除")
	}
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("被拒绝的账本更新或删除留下了部分变更")
	}
	adminReplay, err := store.AllocateOrgPoints(ctx, admin, studentInput)
	if err != nil || !reflect.DeepEqual(adminResult.Receipt, adminReplay.Receipt) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("积分原请求重复扣减、改写冻结回执或生成额外写入", adminReplay, err)
	}
	changed := studentInput
	changed.Points++
	_, err = store.AllocateOrgPoints(ctx, admin, changed)
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("同键异输入留下积分、账本、通知、审计或回执变更")
	}

	now := time.Now().UTC()
	if _, err := connection.Exec(ctx, `INSERT INTO classes(id,organization_id,name,teacher_id,created_at,updated_at) VALUES('quota-class','org-a','积分测试班级','teacher',$1,$1)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO org_member_classes(organization_id,member_id,class_id) VALUES('org-a','teacher-member','quota-class'),('org-a','student-member','quota-class')`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO class_members(class_id,user_id,role) VALUES('quota-class','teacher','teacher'),('quota-class','student','student')`); err != nil {
		t.Fatal(err)
	}
	lots := `[{"id":"teacher-lot","amount":60,"remaining":60,"source":"fixture","createdAt":"2026-01-02T03:04:05Z"}]`
	if _, err := connection.Exec(ctx, `INSERT INTO point_accounts(user_id,balance,held,lifetime_earned,lifetime_spent,expiring_soon,lots,updated_at)
VALUES('teacher',60,0,60,0,0,$1::jsonb,$2)`, lots, now); err != nil {
		t.Fatal(err)
	}
	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a"}
	teacherInput := billing.OrgAllocatePointsInput{UserID: "student", Points: 25, Reason: "课堂阅读表现", RequestKey: "original-teacher-quota"}
	teacherResult, err := store.AllocateOrgPoints(ctx, teacher, teacherInput)
	if err != nil || teacherResult == nil || teacherResult.Quota.Scope != "teacher" || teacherResult.Quota.Remaining != 35 || teacherResult.Receipt.TeacherBalanceAfter == nil || *teacherResult.Receipt.TeacherBalanceAfter != 35 || teacherResult.Receipt.MemberBalanceAfter == nil || *teacherResult.Receipt.MemberBalanceAfter != 268 {
		t.Fatal("教师积分没有从本人批次扣减并给同班学生发放", teacherResult, err)
	}
	if err := connection.QueryRow(ctx, `SELECT balance FROM point_accounts WHERE user_id='teacher'`).Scan(&balance); err != nil || balance != 35 {
		t.Fatal("教师积分余额没有真实扣减", balance, err)
	}
	expiredAt, validAt := now.Add(-time.Minute), now.Add(time.Hour)
	expiringLots, err := json.Marshal([]billing.PointLot{
		{ID: "expired-lot", Amount: 30, Remaining: 30, Source: "到期测试", CreatedAt: now.Add(-48 * time.Hour), ExpiresAt: &expiredAt},
		{ID: "valid-lot", Amount: 30, Remaining: 30, Source: "有效测试", CreatedAt: now.Add(-24 * time.Hour), ExpiresAt: &validAt},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE point_accounts SET balance=60,held=0,lifetime_earned=60,expiring_soon=60,lots=$1::jsonb,updated_at=$2 WHERE user_id='teacher'`, string(expiringLots), now); err != nil {
		t.Fatal(err)
	}
	expiringResult, err := store.AllocateOrgPoints(ctx, teacher, billing.OrgAllocatePointsInput{UserID: "student", Points: 20, Reason: "只使用有效批次", RequestKey: "teacher-expired-lot-first"})
	if err != nil || expiringResult == nil || expiringResult.Receipt.TeacherBalanceAfter == nil || *expiringResult.Receipt.TeacherBalanceAfter != 10 || expiringResult.Receipt.MemberBalanceAfter == nil || *expiringResult.Receipt.MemberBalanceAfter != 288 {
		t.Fatal("教师转分没有先回收到期批次再扣有效余额", expiringResult, err)
	}
	var expiredRows int
	var expiredAmount int64
	if err := connection.QueryRow(ctx, `SELECT count(*),COALESCE(-sum(amount),0) FROM point_ledger WHERE user_id='teacher' AND type='expire'`).Scan(&expiredRows, &expiredAmount); err != nil || expiredRows != 1 || expiredAmount != 30 {
		t.Fatal("教师到期批次没有追加唯一到期账本", expiredRows, expiredAmount, err)
	}
	var expireNotifications int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM user_notifications WHERE user_id='teacher' AND title='课堂积分已到期'`).Scan(&expireNotifications); err != nil || expireNotifications != 1 {
		t.Fatal("教师到期批次没有生成一次通知", expireNotifications, err)
	}
	onlyExpiredLots, err := json.Marshal([]billing.PointLot{{ID: "only-expired", Amount: 5, Remaining: 5, Source: "仅到期", CreatedAt: now.Add(-48 * time.Hour), ExpiresAt: &expiredAt}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE point_accounts SET balance=5,held=0,expiring_soon=5,lots=$1::jsonb,updated_at=$2 WHERE user_id='teacher'`, string(onlyExpiredLots), now); err != nil {
		t.Fatal(err)
	}
	before = institutionCommandRows(t, connection)
	_, err = store.AllocateOrgPoints(ctx, teacher, billing.OrgAllocatePointsInput{UserID: "student", Points: 1, Reason: "仅到期不可发放", RequestKey: "teacher-only-expired"})
	requireCommandBusinessError(t, err, 402)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("仅到期余额失败后留下账户、到期账本、通知、审计或回执")
	}
	var ledgerPosition, ledgerCount, pendingCount, currentLedgerRows int64
	if err := connection.QueryRow(ctx, `SELECT position,count,pending_count FROM point_ledger_order_state WHERE singleton`).Scan(&ledgerPosition, &ledgerCount, &pendingCount); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM point_ledger`).Scan(&currentLedgerRows); err != nil {
		t.Fatal(err)
	}
	if ledgerPosition != currentLedgerRows || ledgerCount != currentLedgerRows || pendingCount != 0 {
		t.Fatal("积分账本序号与兼容历史不一致", ledgerPosition, ledgerCount, pendingCount, currentLedgerRows)
	}
	before = institutionCommandRows(t, connection)
	teacherReplay, err := store.AllocateOrgPoints(ctx, teacher, teacherInput)
	if err != nil || !reflect.DeepEqual(teacherResult.Receipt, teacherReplay.Receipt) || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("教师积分原请求重复扣减或生成额外账本", teacherReplay, err)
	}
	_, err = store.AllocateOrgPoints(ctx, teacher, billing.OrgAllocatePointsInput{UserID: "student", Points: 100, Reason: "余额不足回滚", RequestKey: "insufficient-teacher-quota"})
	requireCommandBusinessError(t, err, 402)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("教师余额不足留下账户、账本、通知、审计或回执")
	}

	recovered, err := store.LoadOrgQuotaCommand(ctx, admin, studentInput.RequestKey)
	if err != nil || !reflect.DeepEqual(adminResult.Receipt, *recovered) {
		t.Fatal("管理员积分恢复没有返回冻结强类型回执", recovered, err)
	}
	if other, err := store.LoadOrgQuotaCommand(ctx, teacher, studentInput.RequestKey); err != nil || other != nil {
		t.Fatal("其他操作者读取了管理员积分原请求", other, err)
	}
	_, err = store.LoadOrgQuotaCommand(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-b", TokenID: "org-session-access"}, studentInput.RequestKey)
	requireCommandBusinessError(t, err, 403)

	legacyKey := "legacy-org-quota"
	if _, err := connection.Exec(ctx, `INSERT INTO org_operation_requests(organization_id,actor_id,request_key,kind,resource_id,user_id,points,digest,status,created_at)
VALUES('org-a','org-admin',$1,'quota.allocate','student','student',9,$2,'succeeded',$3)`, legacyKey, strings.Repeat("a", 64), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	legacy, err := store.LoadOrgQuotaCommand(ctx, admin, legacyKey)
	if err != nil || legacy == nil || !legacy.Legacy || legacy.Points != 9 || legacy.UserID != "student" || legacy.MemberBalanceAfter != nil || legacy.RemainingAfter != nil {
		t.Fatal("旧积分回执没有保持明确 legacy 或伪造历史余额", legacy, err)
	}

	if _, err := connection.Exec(ctx, `UPDATE users SET status='disabled' WHERE id='student'`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id='student-member'`); err != nil {
		t.Fatal(err)
	}
	before = institutionCommandRows(t, connection)
	disabledReplay, err := store.AllocateOrgPoints(ctx, teacher, teacherInput)
	if err != nil || !reflect.DeepEqual(teacherResult.Receipt, disabledReplay.Receipt) {
		t.Fatal("目标停用后教师无法重放原积分回执", disabledReplay, err)
	}
	disabledRecovered, err := store.LoadOrgQuotaCommand(ctx, teacher, teacherInput.RequestKey)
	if err != nil || disabledRecovered == nil || !reflect.DeepEqual(teacherResult.Receipt, *disabledRecovered) {
		t.Fatal("目标停用后教师无法恢复原积分回执", disabledRecovered, err)
	}
	adminReplay, err = store.AllocateOrgPoints(ctx, admin, studentInput)
	if err != nil || !reflect.DeepEqual(adminResult.Receipt, adminReplay.Receipt) {
		t.Fatal("目标停用后管理员无法重放原积分回执", adminReplay, err)
	}
	adminRecovered, err := store.LoadOrgQuotaCommand(ctx, admin, studentInput.RequestKey)
	if err != nil || adminRecovered == nil || !reflect.DeepEqual(adminResult.Receipt, *adminRecovered) {
		t.Fatal("目标停用后管理员无法恢复原积分回执", adminRecovered, err)
	}
	disabledLegacy, err := store.LoadOrgQuotaCommand(ctx, admin, legacyKey)
	if err != nil || disabledLegacy == nil || !disabledLegacy.Legacy || disabledLegacy.Points != 9 || disabledLegacy.MemberBalanceAfter != nil || disabledLegacy.RemainingAfter != nil {
		t.Fatal("目标停用后旧积分回执未保持 legacy 或伪造历史余额", disabledLegacy, err)
	}
	_, err = store.AllocateOrgPoints(ctx, teacher, billing.OrgAllocatePointsInput{UserID: "student", Points: 1, Reason: "生命周期变化后的新请求", RequestKey: "disabled-target-new-quota"})
	requireCommandBusinessError(t, err, 403)
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("原积分回执恢复或失效目标的新请求产生了额外写入")
	}
}

func TestInstitutionQuotaDirectTransactionRollsBackEveryWriteStage(t *testing.T) {
	for _, table := range []string{"organizations", "point_accounts", "point_ledger", "user_notifications", "audit_logs", "org_operation_requests", "application_state"} {
		t.Run(table, func(t *testing.T) {
			store, connection, _ := openDirectoryFixture(t)
			ctx := context.Background()
			if _, err := connection.Exec(ctx, `UPDATE organizations SET quota_points=1000,used_points=0 WHERE id='org-a'`); err != nil {
				t.Fatal(err)
			}
			before := institutionCommandRows(t, connection)
			if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_quota_step() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated quota write failure'; END $$`); err != nil {
				t.Fatal(err)
			}
			query := `CREATE TRIGGER reject_quota_step BEFORE INSERT OR UPDATE ON ` + pgx.Identifier{table}.Sanitize() + ` FOR EACH ROW EXECUTE FUNCTION reject_quota_step()`
			if _, err := connection.Exec(ctx, query); err != nil {
				t.Fatal(err)
			}
			_, err := store.AllocateOrgPoints(ctx, identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}, billing.OrgAllocatePointsInput{
				UserID: "student", Points: 40, Reason: "必须整体回滚", RequestKey: "rollback-org-quota-stage",
			})
			if err == nil || !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
				t.Fatal("积分分配失败留下机构池、账户、账本、通知、审计、回执或兼容状态")
			}
			if _, err := connection.Exec(ctx, `DROP TRIGGER reject_quota_step ON `+pgx.Identifier{table}.Sanitize()); err != nil {
				t.Fatal(err)
			}
		})
	}
}
