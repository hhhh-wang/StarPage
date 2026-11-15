package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type orgMemberBillingInitializer interface {
	Initialize(context.Context, pgx.Tx, string, string, time.Time) (*billing.Account, error)
}

type orgMemberBillingAccounts struct{}

func (orgMemberBillingAccounts) Initialize(ctx context.Context, tx pgx.Tx, organizationID, userID string, now time.Time) (*billing.Account, error) {
	if err := setOwnerContext(ctx, tx, userID, organizationID); err != nil {
		return nil, err
	}
	account := &billing.Account{UserID: userID, Lots: []billing.PointLot{}, UpdatedAt: now}
	_, err := tx.Exec(ctx, `INSERT INTO point_accounts(user_id,balance,held,lifetime_earned,lifetime_spent,expiring_soon,lots,updated_at) VALUES($1,0,0,0,0,0,'[]'::jsonb,$2)`, userID, now)
	return account, err
}

func loadOrgMemberCommandProfile(ctx context.Context, tx pgx.Tx, organizationID, memberID string, lock bool) (*identity.MemberProfile, error) {
	var userID string
	if err := tx.QueryRow(ctx, `SELECT user_id FROM org_members WHERE organization_id=$1 AND id=$2`, organizationID, memberID).Scan(&userID); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("机构成员不存在")
	} else if err != nil {
		return nil, err
	}
	if lock {
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND organization_id=$2 FOR UPDATE`, userID, organizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("成员账号不存在或归属不一致")
		} else if err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM org_members WHERE id=$1 AND user_id=$2 AND organization_id=$3 FOR UPDATE`, memberID, userID, organizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("机构成员不存在")
		} else if err != nil {
			return nil, err
		}
	}
	user, _, _, err := readIdentityUser(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	member, _, err := readIdentityMember(ctx, tx, userID, organizationID)
	if err != nil {
		return nil, err
	}
	value := &identity.MemberProfile{Member: *member, User: *user}
	if member.ID != memberID {
		return nil, apperr.NotFound("机构成员不存在")
	}
	if err := identity.ValidateOrgMemberProfile(*value); err != nil {
		return nil, err
	}
	return value, nil
}

func insertOrgMemberCommandUser(ctx context.Context, tx pgx.Tx, value identity.User, passwordHash string) error {
	if err := setOwnerContext(ctx, tx, value.ID, value.OrganizationID); err != nil {
		return err
	}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "agreement_accepted_at": value.AgreementAcceptedAt}))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO users(id,phone,password_hash,nickname,role,status,organization_id,agreement_version,agreement_accepted_at,password_change_required,preferred_content_language,created_at,updated_at,source_timestamps)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,true,$10,$11,$12,$13::jsonb)`, value.ID, value.Phone, passwordHash, value.Nickname, value.Role, value.Status, value.OrganizationID, value.AgreementVersion, value.AgreementAcceptedAt, value.PreferredContentLanguage, value.CreatedAt, value.UpdatedAt, string(times))
	var conflict *pgconn.PgError
	if errors.As(err, &conflict) && conflict.Code == "23505" && conflict.TableName == "users" && conflict.ConstraintName == "users_phone_key" {
		return apperr.Conflict("手机号已存在")
	}
	return err
}

func insertOrgMemberCommandMember(ctx context.Context, tx pgx.Tx, value identity.OrgMember) error {
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": value.CreatedAt}))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO org_members(id,organization_id,user_id,role,status,title,guardian_name,guardian_phone,guardian_relation,created_at,source_timestamps)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)`, value.ID, value.OrganizationID, value.UserID, value.Role, value.Status, value.Title, value.GuardianName, value.GuardianPhone, value.GuardianRelation, value.CreatedAt, string(times))
	return err
}

func insertOrgMemberCommandAliases(ctx context.Context, tx pgx.Tx, value identity.MemberProfile) error {
	key := identity.LoginAliasKey(value.User.Phone)
	if _, err := tx.Exec(ctx, `INSERT INTO identity_login_aliases(kind,organization_id,alias_key,principal_id) VALUES('user','',$1,$2)`, key, value.User.ID); err != nil {
		return err
	}
	if value.Member.Role == identity.RoleTeacher {
		_, err := tx.Exec(ctx, `INSERT INTO identity_login_aliases(kind,organization_id,alias_key,principal_id) VALUES('org_user',$1,$2,$3)`, value.Member.OrganizationID, key, value.User.ID)
		return err
	}
	return nil
}

func refreshOrgMemberCommandCounts(ctx context.Context, tx pgx.Tx, organizationID string, classIDs []string) ([]compatibilityPatch, error) {
	patches := []compatibilityPatch{}
	seen := map[string]bool{}
	for _, id := range classIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		class, err := loadOrgCommandClass(ctx, tx, organizationID, id, true)
		if err != nil {
			return nil, err
		}
		count, err := orgClassStudentCount(ctx, tx, organizationID, id)
		if err != nil {
			return nil, err
		}
		if class.StudentCount == count {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE classes SET student_count=$3 WHERE id=$1 AND organization_id=$2`, id, organizationID, count); err != nil {
			return nil, err
		}
		class.StudentCount = count
		patches = append(patches, compatibilityPatch{Path: []string{"classes", id}, Value: class, CreateParent: true})
	}
	return patches, nil
}

func revokeOrgMemberCommandSessions(ctx context.Context, tx pgx.Tx, value identity.MemberProfile, now time.Time) ([]compatibilityPatch, error) {
	rows, err := tx.Query(ctx, `UPDATE sessions s SET revoked_at=$2 WHERE s.user_id=$1 AND s.principal_kind IN ('user','org_user') AND s.revoked_at IS NULL
 RETURNING s.id,s.access_jti,s.refresh_jti,(SELECT payload#>ARRAY['sessionsById',s.id] FROM application_state WHERE id=$3)`, value.User.ID, now, applicationStateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	patches := []compatibilityPatch{}
	for rows.Next() {
		var id, access, refresh string
		var body []byte
		if err := rows.Scan(&id, &access, &refresh, &body); err != nil {
			return nil, err
		}
		var record identity.SessionRecord
		if json.Unmarshal(body, &record) != nil || record.ID != id || record.UserID != value.User.ID || record.AccessJTI != access || record.RefreshJTI != refresh || record.RevokedAt != nil {
			return nil, errors.New("original member session compatibility evidence is invalid")
		}
		record.RevokedAt = &now
		patches = append(patches, compatibilityPatch{Path: []string{"sessionsById", id}, Value: record, CreateParent: true})
	}
	return patches, rows.Err()
}

func mergeOrgMemberCommandPatches(previous, incoming []compatibilityPatch) ([]compatibilityPatch, error) {
	indexes := map[string]int{}
	for i, patch := range previous {
		indexes[strings.Join(patch.Path, "\x00")] = i
	}
	for _, patch := range incoming {
		key := strings.Join(patch.Path, "\x00")
		index, exists := indexes[key]
		if !exists {
			indexes[key] = len(previous)
			previous = append(previous, patch)
			continue
		}
		if patch.Prepend {
			before, validBefore := previous[index].Value.([]admin.AuditLog)
			after, validAfter := patch.Value.([]admin.AuditLog)
			if !validBefore || !validAfter || !previous[index].Prepend {
				return nil, errors.New("member command audit patch cannot merge")
			}
			patch.Value = append(append([]admin.AuditLog(nil), after...), before...)
		}
		previous[index] = patch
	}
	return previous, nil
}
