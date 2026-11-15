package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

type identityProjection struct {
	editorProjection
	Admins           map[string]*identity.Admin         `json:"admins"`
	AdminCredentials map[string]struct{ Hash string }   `json:"adminCredentials"`
	OrgAdmins        map[string]*identity.OrgAdmin      `json:"orgAdmins"`
	OrgCredentials   map[string]struct{ Hash string }   `json:"orgCredentials"`
	Members          map[string]*identity.OrgMember     `json:"orgMembers"`
	Sessions         map[string]*identity.SessionRecord `json:"sessionsById"`
	Revocations      map[string]time.Time               `json:"revokedTokens"`
	Failures         map[string]struct {
		Count    int
		LockedAt time.Time
	} `json:"loginFailures"`
}

func syncIdentityProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous identityProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return errors.New("identity compatibility snapshot is invalid")
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return errors.New("previous identity compatibility snapshot is invalid")
		}
	}
	if current.Users == nil && current.Admins == nil && current.Organizations == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Organizations) {
		org := current.Organizations[id]
		if org == nil || org.ID != id || org.Code == "" {
			return errors.New("identity organization is invalid")
		}
		if !initial && projectionEqual(org, previous.Organizations[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, "", id); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "name": org.Name, "code": org.Code, "contact": org.Contact, "phone": org.Phone, "brand_color": firstValue(org.BrandColor, "#2D6A4F"), "status": org.Status, "quota_points": org.QuotaPoints, "used_points": org.UsedPoints, "storage_quota_mb": org.StorageQuota, "plan_id": nullableValue(org.PlanID), "plan_name": org.PlanName, "plan_expires_at": org.PlanExpiresAt, "minor_policy": org.MinorPolicy, "created_at": org.CreatedAt, "updated_at": org.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "organizations", id, fields, map[string]any{"plan_id": nil, "plan_name": "", "plan_expires_at": nil, "minor_policy": nil}, true); err != nil {
				return err
			}
		}
		if err := upsertIdentityFields(ctx, tx, "organizations", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Users) {
		user := current.Users[id]
		if user == nil || user.ID != id || user.Phone == "" {
			return errors.New("identity user is invalid")
		}
		if user.OrganizationID != "" && current.Organizations[user.OrganizationID] == nil {
			return errors.New("identity user references a missing organization")
		}
		if !initial && projectionEqual(user, previous.Users[id]) && projectionEqual(current.Security[id], previous.Security[id]) && current.Credentials[id].Hash == previous.Credentials[id].Hash {
			continue
		}
		if err := setOwnerContext(ctx, tx, id, user.OrganizationID); err != nil {
			return err
		}
		security := current.Security[id]
		fields := map[string]any{"id": id, "phone": user.Phone, "email": nullableValue(user.Email), "password_hash": current.Credentials[id].Hash, "nickname": user.Nickname, "avatar_url": user.AvatarURL, "bio": user.Bio, "role": user.Role, "status": user.Status, "kid_mode": user.KidMode, "minor": user.Minor, "invite_code": nullableValue(user.InviteCode), "invited_by": nullableValue(user.InvitedBy), "channel_id": user.ChannelID, "organization_id": nullableValue(user.OrganizationID), "agreement_version": user.AgreementVersion, "agreement_accepted_at": user.AgreementAcceptedAt, "last_daily_checkin_at": user.LastDailyCheckinAt, "consecutive_checkin_days": user.ConsecutiveCheckinDays, "preferred_content_language": firstValue(user.PreferredContentLanguage, "zh-CN"), "password_change_required": security.PasswordChangeRequired, "failed_login_attempts": security.FailedLoginAttempts, "locked_until": security.LockedUntil, "last_login_at": user.LastLoginAt, "export_watermark": user.ExportWatermark, "rate_limited_until": user.RateLimitedUntil, "rate_limit_reason": user.RateLimitReason, "created_at": user.CreatedAt, "updated_at": user.UpdatedAt, "deleted_at": security.DeletedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "users", id, fields, map[string]any{"email": nil, "invite_code": nil, "invited_by": nil, "channel_id": "", "last_daily_checkin_at": nil, "consecutive_checkin_days": 0, "export_watermark": "", "rate_limited_until": nil, "rate_limit_reason": ""}, true); err != nil {
				return err
			}
		}
		delete(fields, "invited_by")
		if err := upsertIdentityFields(ctx, tx, "users", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Users) {
		user := current.Users[id]
		if !initial && user.InvitedBy == previousUserInviter(previous, id) {
			continue
		}
		if user.InvitedBy != "" && current.Users[user.InvitedBy] == nil {
			return errors.New("identity inviter is missing")
		}
		if err := setOwnerContext(ctx, tx, id, user.OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET invited_by=NULLIF($2,'') WHERE id=$1 AND invited_by IS DISTINCT FROM NULLIF($2,'')`, id, user.InvitedBy); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Admins) {
		admin := current.Admins[id]
		if admin == nil || admin.ID != id || admin.Username == "" {
			return errors.New("identity administrator is invalid")
		}
		if !initial && projectionEqual(admin, previous.Admins[id]) && current.AdminCredentials[id].Hash == previous.AdminCredentials[id].Hash {
			continue
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, id, ""); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "username": admin.Username, "password_hash": current.AdminCredentials[id].Hash, "display_name": admin.DisplayName, "role": admin.Role, "status": admin.Status, "two_factor_enabled": admin.TwoFactor, "data_scope": firstValue(admin.AllowDataScope, "all"), "session_version": admin.SessionVersion, "last_login_at": admin.LastLoginAt, "last_login_ip": identityInet(admin.LastLoginIP), "last_login_ip_text": admin.LastLoginIP, "created_at": admin.CreatedAt, "updated_at": admin.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "admin_users", id, fields, map[string]any{"last_login_ip_text": ""}, false); err != nil {
				return err
			}
		}
		if err := upsertIdentityFields(ctx, tx, "admin_users", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.OrgAdmins) {
		admin := current.OrgAdmins[id]
		if admin == nil || admin.ID != id || current.Organizations[admin.OrganizationID] == nil {
			return errors.New("identity institution administrator is invalid")
		}
		if !initial && projectionEqual(admin, previous.OrgAdmins[id]) && current.OrgCredentials[id].Hash == previous.OrgCredentials[id].Hash {
			continue
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalOrgAdmin, id, admin.OrganizationID); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "organization_id": admin.OrganizationID, "username": admin.Username, "password_hash": current.OrgCredentials[id].Hash, "display_name": admin.DisplayName, "role": admin.Role, "status": admin.Status, "last_login_at": admin.LastLoginAt, "created_at": admin.CreatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "org_admins", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertIdentityFields(ctx, tx, "org_admins", fields); err != nil {
			return err
		}
	}
	if err := syncEducationClassAnchors(ctx, tx, payload, previousPayload, initial); err != nil {
		return err
	}
	memberPairs := map[string]bool{}
	for _, id := range sortedIDs(current.Members) {
		member := current.Members[id]
		if member == nil || member.ID != id || current.Organizations[member.OrganizationID] == nil || current.Users[member.UserID] == nil {
			return errors.New("identity institution member is invalid")
		}
		pair := member.OrganizationID + "\x00" + member.UserID
		if memberPairs[pair] {
			return errors.New("duplicate institution membership cannot be silently merged")
		}
		memberPairs[pair] = true
		if err := setOwnerContext(ctx, tx, member.UserID, member.OrganizationID); err != nil {
			return err
		}
		if initial || !projectionEqual(member, previous.Members[id]) {
			fields := map[string]any{"id": id, "organization_id": member.OrganizationID, "user_id": member.UserID, "role": member.Role, "status": member.Status, "title": member.Title, "guardian_name": member.GuardianName, "guardian_phone": member.GuardianPhone, "guardian_relation": member.GuardianRelation, "created_at": member.CreatedAt}
			if initial {
				if err := validateIdentityInitial(ctx, tx, "org_members", id, fields, map[string]any{"guardian_name": "", "guardian_phone": "", "guardian_relation": ""}, false); err != nil {
					return err
				}
			}
			if err := upsertIdentityFields(ctx, tx, "org_members", fields); err != nil {
				return err
			}
		}
		if err := syncIdentityClasses(ctx, tx, *member, initial); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(previous.Members) {
		if current.Members[id] != nil {
			continue
		}
		member := previous.Members[id]
		if member == nil {
			return errors.New("previous institution member is invalid")
		}
		if err := setOwnerContext(ctx, tx, member.UserID, member.OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id=$1 AND organization_id=$2`, id, member.OrganizationID); err != nil {
			return err
		}
	}
	if err := syncIdentityAliases(ctx, tx, current, previous, initial); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Sessions) {
		record := current.Sessions[id]
		if record == nil || record.ID != id || record.AccessJTI == "" || record.RefreshJTI == "" || record.Subject() == "" {
			return errors.New("identity session is invalid")
		}
		if !initial && projectionEqual(record, previous.Sessions[id]) {
			continue
		}
		if err := syncIdentitySession(ctx, tx, current, *record, initial); err != nil {
			return err
		}
	}
	for _, jti := range sortedIDs(current.Revocations) {
		if jti == "" {
			return errors.New("revoked identity token is invalid")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO identity_revoked_tokens(jti,expires_at) VALUES($1,$2) ON CONFLICT(jti) DO UPDATE SET expires_at=GREATEST(identity_revoked_tokens.expires_at,EXCLUDED.expires_at)`, jti, current.Revocations[jti]); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(current.Failures) {
		failure := current.Failures[key]
		if _, err := tx.Exec(ctx, `INSERT INTO identity_login_failures(key_hash,failure_count,locked_until) VALUES($1,$2,$3) ON CONFLICT(key_hash) DO UPDATE SET failure_count=EXCLUDED.failure_count,locked_until=EXCLUDED.locked_until`, identity.LoginAliasKey(key), failure.Count, failure.LockedAt); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(previous.Failures) {
		if _, ok := current.Failures[key]; ok {
			continue
		}
		if _, err := tx.Exec(ctx, `DELETE FROM identity_login_failures WHERE key_hash=$1`, identity.LoginAliasKey(key)); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET identity_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func previousUserInviter(previous identityProjection, id string) string {
	if previous.Users[id] != nil {
		return previous.Users[id].InvitedBy
	}
	return ""
}

func identityInet(value string) any {
	if net.ParseIP(value) == nil {
		return nil
	}
	return value
}

func upsertIdentityFields(ctx context.Context, tx pgx.Tx, table string, fields map[string]any) error {
	switch table {
	case "users", "organizations", "admin_users", "org_admins", "org_members":
	default:
		return errors.New("unsupported identity table")
	}
	addSourceTimestamps(table, fields)
	if table == "org_members" {
		available, err := orgCommandSchema(ctx, tx)
		if err != nil {
			return err
		}
		if !available {
			delete(fields, "source_timestamps")
		}
	}
	columns := sortedIDs(fields)
	names, values, updates := []string{}, []string{}, []string{}
	args := []any{}
	for i, column := range columns {
		quoted := pgx.Identifier{column}.Sanitize()
		names = append(names, quoted)
		values = append(values, fmt.Sprintf("$%d", i+1))
		value := fields[column]
		if column == "source_timestamps" {
			body, err := json.Marshal(value)
			if err != nil {
				return err
			}
			value = json.RawMessage(body)
		}
		args = append(args, value)
		if column != "id" && column != "created_at" {
			if column == "source_timestamps" {
				updates = append(updates, `source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(`+pgx.Identifier{table}.Sanitize()+`.source_timestamps->'values','{}'::jsonb)||(EXCLUDED.source_timestamps->'values'))`)
			} else {
				updates = append(updates, quoted+"=EXCLUDED."+quoted)
			}
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO `+pgx.Identifier{table}.Sanitize()+`(`+strings.Join(names, ",")+`) VALUES(`+strings.Join(values, ",")+`) ON CONFLICT(id) DO UPDATE SET `+strings.Join(updates, ","), args...)
	return err
}

func validateIdentityInitial(ctx context.Context, tx pgx.Tx, table, id string, fields, fillDefaults map[string]any, anchor bool) error {
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(source) FROM `+pgx.Identifier{table}.Sanitize()+` source WHERE id=$1`, id).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	var row map[string]any
	if err := json.Unmarshal(body, &row); err != nil {
		return err
	}
	if err := validateSourceTimestampFields(table, row, fields); err != nil {
		return err
	}
	expected := map[string]any{}
	for key, value := range fields {
		expected[key] = value
	}
	for key, value := range fillDefaults {
		if projectionEqual(row[key], value) {
			delete(expected, key)
		}
	}
	if anchor {
		var marker int
		var committedAt time.Time
		if err := tx.QueryRow(ctx, `SELECT editor_projection_version,updated_at FROM application_state WHERE id=$1`, applicationStateID).Scan(&marker, &committedAt); err != nil {
			return err
		}
		if marker == 1 {
			if actual, ok := row["updated_at"].(string); ok {
				if parsed, err := time.Parse(time.RFC3339Nano, actual); err == nil {
					if original, ok := fields["updated_at"].(time.Time); ok && !parsed.Before(original.Truncate(time.Microsecond)) && !parsed.After(committedAt) {
						delete(expected, "updated_at")
					}
				}
			}
		}
	}
	_, err := existingProjectionRow(ctx, tx, table, id, expected)
	return err
}

func syncIdentityClasses(ctx context.Context, tx pgx.Tx, member identity.OrgMember, initial bool) error {
	wanted := map[string]bool{}
	for _, id := range member.ClassIDs {
		if id == "" || wanted[id] {
			return errors.New("institution member class mapping is invalid")
		}
		wanted[id] = true
	}
	rows, err := tx.Query(ctx, `SELECT class_id FROM org_member_classes WHERE member_id=$1 AND organization_id=$2`, member.ID, member.OrganizationID)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		existing[id] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if initial && len(existing) > 0 && !reflect.DeepEqual(existing, wanted) {
		return errors.New("existing institution class mapping conflicts with compatibility snapshot")
	}
	for _, id := range sortedIDs(existing) {
		if wanted[id] {
			continue
		}
		if _, err := tx.Exec(ctx, `DELETE FROM org_member_classes WHERE member_id=$1 AND organization_id=$2 AND class_id=$3`, member.ID, member.OrganizationID, id); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(wanted) {
		if existing[id] {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO org_member_classes(organization_id,member_id,class_id) VALUES($1,$2,$3)`, member.OrganizationID, member.ID, id); err != nil {
			return err
		}
	}
	return nil
}

func syncIdentityAliases(ctx context.Context, tx pgx.Tx, current, previous identityProjection, initial bool) error {
	type alias struct{ kind, organizationID, subject, account string }
	aliases := []alias{}
	for _, user := range current.Users {
		aliases = append(aliases, alias{identity.PrincipalUser, "", user.ID, user.Phone})
		if user.Email != "" {
			aliases = append(aliases, alias{identity.PrincipalUser, "", user.ID, user.Email})
		}
	}
	for _, admin := range current.Admins {
		aliases = append(aliases, alias{identity.PrincipalAdmin, "", admin.ID, admin.Username})
	}
	for _, org := range current.Organizations {
		aliases = append(aliases, alias{"organization", "", org.ID, org.Code})
	}
	for _, admin := range current.OrgAdmins {
		aliases = append(aliases, alias{identity.PrincipalOrgAdmin, admin.OrganizationID, admin.ID, admin.Username})
	}
	for _, member := range current.Members {
		user := current.Users[member.UserID]
		if member.Role == identity.RoleTeacher && user != nil {
			aliases = append(aliases, alias{identity.PrincipalOrgUser, member.OrganizationID, user.ID, user.Phone})
		}
	}
	keys := map[string]alias{}
	for _, value := range aliases {
		key := value.kind + "\x00" + value.organizationID + "\x00" + identity.LoginAliasKey(value.account)
		if existing, ok := keys[key]; ok && existing.subject != value.subject {
			return errors.New("identity login aliases are ambiguous")
		}
		keys[key] = value
	}
	for _, key := range sortedIDs(keys) {
		value := keys[key]
		digest := identity.LoginAliasKey(value.account)
		if _, err := tx.Exec(ctx, `INSERT INTO identity_login_aliases(kind,organization_id,alias_key,principal_id) VALUES($1,$2,$3,$4) ON CONFLICT(kind,organization_id,alias_key) DO UPDATE SET principal_id=EXCLUDED.principal_id WHERE identity_login_aliases.principal_id=EXCLUDED.principal_id`, value.kind, value.organizationID, digest, value.subject); err != nil {
			return err
		}
		var saved string
		if err := tx.QueryRow(ctx, `SELECT principal_id FROM identity_login_aliases WHERE kind=$1 AND organization_id=$2 AND alias_key=$3`, value.kind, value.organizationID, digest).Scan(&saved); err != nil {
			return err
		}
		if saved != value.subject {
			return errors.New("existing identity alias belongs to another principal")
		}
	}
	if initial {
		return nil
	}
	// Remove only aliases attributable to the prior snapshot; unknown SQL identities are retained.
	priorAliases := []alias{}
	for _, user := range previous.Users {
		if user == nil {
			return errors.New("previous identity user is invalid")
		}
		priorAliases = append(priorAliases, alias{identity.PrincipalUser, "", user.ID, user.Phone})
		if user.Email != "" {
			priorAliases = append(priorAliases, alias{identity.PrincipalUser, "", user.ID, user.Email})
		}
	}
	for _, admin := range previous.Admins {
		if admin == nil {
			return errors.New("previous identity administrator is invalid")
		}
		priorAliases = append(priorAliases, alias{identity.PrincipalAdmin, "", admin.ID, admin.Username})
	}
	for _, org := range previous.Organizations {
		if org == nil {
			return errors.New("previous identity organization is invalid")
		}
		priorAliases = append(priorAliases, alias{"organization", "", org.ID, org.Code})
	}
	for _, admin := range previous.OrgAdmins {
		if admin == nil {
			return errors.New("previous institution administrator is invalid")
		}
		priorAliases = append(priorAliases, alias{identity.PrincipalOrgAdmin, admin.OrganizationID, admin.ID, admin.Username})
	}
	for _, member := range previous.Members {
		if member == nil {
			return errors.New("previous institution member is invalid")
		}
		if user := previous.Users[member.UserID]; member.Role == identity.RoleTeacher && user != nil {
			priorAliases = append(priorAliases, alias{identity.PrincipalOrgUser, member.OrganizationID, user.ID, user.Phone})
		}
	}
	for _, value := range priorAliases {
		digest := identity.LoginAliasKey(value.account)
		key := value.kind + "\x00" + value.organizationID + "\x00" + digest
		if _, ok := keys[key]; ok {
			continue
		}
		if _, err := tx.Exec(ctx, `DELETE FROM identity_login_aliases WHERE kind=$1 AND organization_id=$2 AND alias_key=$3 AND principal_id=$4`, value.kind, value.organizationID, digest, value.subject); err != nil {
			return err
		}
	}
	return nil
}

func syncIdentitySession(ctx context.Context, tx pgx.Tx, current identityProjection, record identity.SessionRecord, initial bool) error {
	kind, subject := record.PrincipalKind(), record.Subject()
	if kind == identity.PrincipalUser && record.OrganizationID == "" {
		if user := current.Users[subject]; user != nil {
			record.OrganizationID = user.OrganizationID
		}
	}
	if err := setIdentityContext(ctx, tx, kind, subject, record.OrganizationID); err != nil {
		return err
	}
	var savedKind string
	savedErr := tx.QueryRow(ctx, `SELECT principal_kind FROM sessions WHERE id=$1`, record.ID).Scan(&savedKind)
	if savedErr != nil && !errors.Is(savedErr, pgx.ErrNoRows) {
		return savedErr
	}
	if savedErr == nil && savedKind != "" {
		var userID, adminID, orgAdminID any
		tokenType := "access"
		switch kind {
		case identity.PrincipalUser:
			userID = subject
		case identity.PrincipalAdmin:
			adminID = subject
			tokenType = "admin"
		case identity.PrincipalOrgAdmin:
			orgAdminID = subject
			tokenType = "org"
		case identity.PrincipalOrgUser:
			userID = subject
			tokenType = "org"
		default:
			return errors.New("identity session principal kind is invalid")
		}
		fields := map[string]any{"id": record.ID, "principal_kind": kind, "user_id": userID, "admin_id": adminID, "org_admin_id": orgAdminID, "organization_id": nullableValue(record.OrganizationID), "token_type": tokenType, "access_jti": record.AccessJTI, "refresh_jti": record.RefreshJTI, "device": record.Device, "ip_text": record.IP, "user_agent": record.UserAgent, "created_at": record.CreatedAt, "expires_at": record.ExpiresAt}
		if err := validateIdentityInitial(ctx, tx, "sessions", record.ID, fields, nil, false); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$2),last_active_at=GREATEST(last_active_at,$3) WHERE id=$1`, record.ID, record.RevokedAt, record.LastActive)
		return err
	}
	var authVersion, orgVersion, memberVersion int64
	tokenType := "access"
	var userID, adminID, orgAdminID any
	switch kind {
	case identity.PrincipalUser, identity.PrincipalOrgUser:
		user := current.Users[subject]
		if user == nil || user.OrganizationID != record.OrganizationID {
			return errors.New("identity session user ownership is invalid")
		}
		userID = subject
		if err := tx.QueryRow(ctx, `SELECT auth_version FROM users WHERE id=$1`, subject).Scan(&authVersion); err != nil {
			return err
		}
		if kind == identity.PrincipalOrgUser {
			tokenType = "org"
			if err := tx.QueryRow(ctx, `SELECT auth_version FROM org_members WHERE user_id=$1 AND organization_id=$2`, subject, record.OrganizationID).Scan(&memberVersion); err != nil {
				return err
			}
		}
	case identity.PrincipalAdmin:
		if current.Admins[subject] == nil {
			return errors.New("identity session administrator is missing")
		}
		adminID = subject
		tokenType = "admin"
		if err := tx.QueryRow(ctx, `SELECT auth_version FROM admin_users WHERE id=$1`, subject).Scan(&authVersion); err != nil {
			return err
		}
	case identity.PrincipalOrgAdmin:
		admin := current.OrgAdmins[subject]
		if admin == nil || admin.OrganizationID != record.OrganizationID {
			return errors.New("identity session institution ownership is invalid")
		}
		orgAdminID = subject
		tokenType = "org"
		if err := tx.QueryRow(ctx, `SELECT auth_version FROM org_admins WHERE id=$1 AND organization_id=$2`, subject, record.OrganizationID).Scan(&authVersion); err != nil {
			return err
		}
	default:
		return errors.New("identity session principal kind is invalid")
	}
	if tokenType == "org" {
		if err := tx.QueryRow(ctx, `SELECT auth_version FROM organizations WHERE id=$1`, record.OrganizationID).Scan(&orgVersion); err != nil {
			return err
		}
	}
	fields := map[string]any{"id": record.ID, "principal_kind": kind, "user_id": userID, "admin_id": adminID, "org_admin_id": orgAdminID, "organization_id": nullableValue(record.OrganizationID), "token_type": tokenType, "access_jti": record.AccessJTI, "refresh_jti": record.RefreshJTI, "device": record.Device, "ip_text": record.IP, "user_agent": record.UserAgent, "created_at": record.CreatedAt, "expires_at": record.ExpiresAt}
	if savedErr == nil {
		defaults := map[string]any{}
		if initial && savedKind == "" {
			defaults = map[string]any{"principal_kind": "", "organization_id": nil, "access_jti": "", "refresh_jti": "", "ip_text": ""}
		}
		if err := validateIdentityInitial(ctx, tx, "sessions", record.ID, fields, defaults, false); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE sessions SET principal_kind=$2,organization_id=NULLIF($3,''),access_jti=$4,refresh_jti=$5,ip_text=$6,auth_version=$7,organization_auth_version=$8,member_auth_version=$9,revoked_at=COALESCE(revoked_at,$10),last_active_at=GREATEST(last_active_at,$11) WHERE id=$1`, record.ID, kind, record.OrganizationID, record.AccessJTI, record.RefreshJTI, record.IP, authVersion, orgVersion, memberVersion, record.RevokedAt, record.LastActive)
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO sessions(id,principal_kind,user_id,admin_id,org_admin_id,organization_id,token_type,access_jti,refresh_jti,device,ip,ip_text,user_agent,created_at,last_active_at,expires_at,revoked_at,auth_version,organization_auth_version,member_auth_version)
 VALUES($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`, record.ID, kind, userID, adminID, orgAdminID, record.OrganizationID, tokenType, record.AccessJTI, record.RefreshJTI, record.Device, identityInet(record.IP), record.IP, record.UserAgent, record.CreatedAt, record.LastActive, record.ExpiresAt, record.RevokedAt, authVersion, orgVersion, memberVersion)
	return err
}
