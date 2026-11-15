package database

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/jackc/pgx/v5"
)

func openInstitutionLegacyFixture(t *testing.T) (*StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	entries, err := os.ReadDir("../../../db/migrations")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		if entry.Name() <= "000070_admin_mfa_commands.sql" && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	url, schema, connection := databaseFixture(t, names...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body := statisticsFixtureBody(t)
	created := body["classes"].(map[string]*education.ClassGroup)["class-a"].CreatedAt.Add(321 * time.Nanosecond)
	body["classes"].(map[string]*education.ClassGroup)["class-a"].CreatedAt = created
	body["orgMembers"].(map[string]*identity.OrgMember)["student-member"].CreatedAt = created.Add(17 * time.Nanosecond)
	body["orgOperations"] = map[string]*orgadmin.StoredOperation{"org-a:org-admin:legacy-original-class": {Operation: orgadmin.Operation{RequestKey: "legacy-original-class", OrganizationID: "org-a", ActorID: "org-admin", Kind: "class.create", ResourceID: "class-a", Status: "succeeded", CreatedAt: created.Add(19 * time.Nanosecond)}, Digest: strings.Repeat("a", 64)}}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal("旧070来源准备失败", err)
	}
	return store, connection, body
}

func migrateInstitutionCommands(t *testing.T, connection *pgx.Conn) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("../../../db/migrations", "000071_institution_commands.sql"))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(body), "-- +goose Down")
	if _, err := connection.Exec(context.Background(), parts[0]); err != nil {
		t.Fatal(err)
	}
}

func TestInstitutionCommandLegacyBackfillPreservesSourceTimeAndOriginalResults(t *testing.T) {
	store, connection, body := openInstitutionLegacyFixture(t)
	ctx := context.Background()
	migrateInstitutionCommands(t, connection)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal("旧班级/成员/原回执精度回填失败", err)
	}
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	state, err := store.LoadInstitution(ctx, actor, "classes.read")
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range state.Classes {
		if class.ID == "class-a" && (!class.CreatedAt.Equal(body["classes"].(map[string]*education.ClassGroup)[class.ID].CreatedAt) || !reflect.DeepEqual(class.CourseIDs, []string{"private-course", "public-course"})) {
			t.Fatal("回填丢失班级原时间或课程顺序")
		}
	}
	operation, err := store.LoadOperation(ctx, actor, "legacy-original-class")
	if err != nil || !operation.CreatedAt.Equal(body["orgOperations"].(map[string]*orgadmin.StoredOperation)["org-a:org-admin:legacy-original-class"].CreatedAt) {
		t.Fatal("旧请求原时间没有恢复", err)
	}
	var marker int
	if err := connection.QueryRow(ctx, `SELECT org_command_projection_version FROM application_state`).Scan(&marker); err != nil || marker != 1 {
		t.Fatal("机构命令标记未完成", err)
	}
	before := institutionCommandRows(t, connection)
	_, payload, err = store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal(err)
	}
	if before["org_operation_requests"] != institutionCommandRows(t, connection)["org_operation_requests"] {
		t.Fatal("普通兼容保存改写旧原回执")
	}
}

func TestInstitutionCommandInitialExtraEvidenceAndFrozenResultCannotBeLost(t *testing.T) {
	for _, fault := range []string{"extra-sql", "result-missing", "source-time"} {
		t.Run(fault, func(t *testing.T) {
			store, connection, _ := openInstitutionLegacyFixture(t)
			ctx := context.Background()
			migrateInstitutionCommands(t, connection)
			switch fault {
			case "extra-sql":
				if _, err := connection.Exec(ctx, `INSERT INTO org_operation_requests(organization_id,actor_id,request_key,kind,resource_id,digest,status,created_at,result) VALUES('org-a','org-admin','sql-extra-original','class.create','class-a',repeat('b',64),'succeeded',clock_timestamp(),'{"id":"sql-original"}'::jsonb)`); err != nil {
					t.Fatal(err)
				}
			case "result-missing":
				if _, err := connection.Exec(ctx, `DROP TRIGGER org_operation_requests_immutable ON org_operation_requests;UPDATE org_operation_requests SET result='{"original":"frozen"}'::jsonb WHERE request_key='legacy-original-class'`); err != nil {
					t.Fatal(err)
				}
			case "source-time":
				if _, err := connection.Exec(ctx, `UPDATE classes SET created_at=created_at+interval '1 second' WHERE id='class-a'`); err != nil {
					t.Fatal(err)
				}
			}
			before := institutionCommandRows(t, connection)
			_, payload, err := store.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Save(ctx, 1, payload); err == nil {
				t.Fatal("机构初次来源差异或缺失冻结结果未被拒绝")
			}
			if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
				t.Fatal("失败回填修改原SQL证据")
			}
		})
	}
}

func TestInstitutionCommandFrozenReceiptRejectsSnapshotRemoval(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a"}
	if _, err := store.SetInstitutionFeaturedWork(ctx, actor, "student-work", education.InstitutionFeaturedInput{Note: "原冻结推荐", RequestKey: "frozen-receipt-original"}, true); err != nil {
		t.Fatal(err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var candidate map[string]json.RawMessage
	if err := json.Unmarshal(payload, &candidate); err != nil {
		t.Fatal(err)
	}
	delete(candidate, "orgOperations")
	changed, err := json.Marshal(candidate)
	if err != nil {
		t.Fatal(err)
	}
	before := institutionCommandRows(t, connection)
	if err := store.Save(ctx, 1, changed); err == nil {
		t.Fatal("普通兼容快照可丢弃机构原回执")
	}
	if !reflect.DeepEqual(before, institutionCommandRows(t, connection)) {
		t.Fatal("拒绝移除回执后仍写入候选")
	}
}
