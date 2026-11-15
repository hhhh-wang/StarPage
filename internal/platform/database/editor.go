package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ editor.Repository = (*StateStore)(nil)

type editorProjection struct {
	Users       map[string]*identity.User        `json:"users"`
	Credentials map[string]struct{ Hash string } `json:"userCredentials"`
	Security    map[string]struct {
		PasswordChangeRequired bool       `json:"passwordChangeRequired"`
		FailedLoginAttempts    int        `json:"failedLoginAttempts"`
		LockedUntil            *time.Time `json:"lockedUntil"`
		DeletedAt              *time.Time `json:"deletedAt"`
	} `json:"userSecurity"`
	Organizations map[string]*identity.Organization `json:"organizations"`
	Series        map[string]*content.Series        `json:"series"`
	Works         map[string]*content.Work          `json:"works"`
	Documents     map[string]*editor.Document       `json:"documents"`
	Revisions     map[string][]*editor.Revision     `json:"revisions"`
	Commands      map[string]editor.StoredCommand   `json:"editorCommands"`
}

func setOwnerContext(ctx context.Context, tx pgx.Tx, ownerID, organizationID string) error {
	_, err := tx.Exec(ctx, "SELECT set_config('app.user_id',$1,true),set_config('app.organization_id',$2,true)", ownerID, organizationID)
	return err
}

func sortedIDs[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func syncEditorProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var projection editorProjection
	if err := json.Unmarshal(payload, &projection); err != nil {
		return errors.New("editor compatibility snapshot is invalid")
	}
	var previous editorProjection
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return errors.New("previous editor compatibility snapshot is invalid")
		}
	}
	if projection.Works == nil && projection.Documents == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.repository_projection','1',true)"); err != nil {
		return err
	}
	for id, document := range projection.Documents {
		work := projection.Works[id]
		if document == nil || document.WorkID != id || work == nil || work.ID != id || projection.Users[work.OwnerID] == nil || document.SchemaVersion != editor.DocumentSchemaVersion || document.Revision < 1 {
			return fmt.Errorf("editor projection has invalid document ownership or schema for %s", id)
		}
	}
	for id, work := range projection.Works {
		if work == nil || work.ID != id || work.OwnerID == "" || projection.Users[work.OwnerID] == nil {
			return fmt.Errorf("editor projection has invalid work ownership for %s", id)
		}
	}
	for workID, revisions := range projection.Revisions {
		if projection.Works[workID] == nil {
			return fmt.Errorf("editor projection has orphan history for %s", workID)
		}
		seen := map[string]bool{}
		for _, revision := range revisions {
			if revision == nil || revision.ID == "" || revision.WorkID != workID || revision.Document.WorkID != workID || revision.Revision < 1 || revision.Revision != revision.Document.Revision || revision.Document.SchemaVersion != editor.DocumentSchemaVersion || seen[revision.ID] {
				return fmt.Errorf("editor projection has invalid history for %s", workID)
			}
			seen[revision.ID] = true
		}
	}
	// The compatibility adapter materializes FK anchors from the same authoritative snapshot, never from request fields.
	for _, id := range sortedIDs(projection.Organizations) {
		organization := projection.Organizations[id]
		if organization == nil || organization.ID != id || organization.Code == "" {
			return errors.New("editor projection has invalid organization")
		}
		if !initial && projectionEqual(organization, previous.Organizations[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, "", id); err != nil {
			return err
		}
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "organizations", id, map[string]any{"name": organization.Name, "code": organization.Code, "contact": organization.Contact, "phone": organization.Phone, "brand_color": firstValue(organization.BrandColor, "#2D6A4F"), "status": organization.Status, "quota_points": organization.QuotaPoints, "used_points": organization.UsedPoints, "storage_quota_mb": organization.StorageQuota, "created_at": organization.CreatedAt, "updated_at": organization.UpdatedAt})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO organizations(id,name,code,contact,phone,brand_color,status,quota_points,used_points,storage_quota_mb,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,code=EXCLUDED.code,contact=EXCLUDED.contact,phone=EXCLUDED.phone,brand_color=EXCLUDED.brand_color,status=EXCLUDED.status,quota_points=EXCLUDED.quota_points,used_points=EXCLUDED.used_points,storage_quota_mb=EXCLUDED.storage_quota_mb,updated_at=EXCLUDED.updated_at`, id, organization.Name, organization.Code, organization.Contact, organization.Phone, firstValue(organization.BrandColor, "#2D6A4F"), organization.Status, organization.QuotaPoints, organization.UsedPoints, organization.StorageQuota, organization.CreatedAt, organization.UpdatedAt); err != nil {
			return fmt.Errorf("materialize organization: %w", err)
		}
	}
	for _, id := range sortedIDs(projection.Users) {
		user := projection.Users[id]
		if user == nil || user.ID != id || user.Phone == "" {
			return errors.New("editor projection has invalid owner")
		}
		if !initial && projectionEqual(user, previous.Users[id]) && projectionEqual(projection.Security[id], previous.Security[id]) && projection.Credentials[id].Hash == previous.Credentials[id].Hash {
			continue
		}
		if user.OrganizationID != "" && projection.Organizations[user.OrganizationID] == nil {
			return errors.New("editor projection owner references missing organization")
		}
		if err := setOwnerContext(ctx, tx, id, user.OrganizationID); err != nil {
			return err
		}
		security := projection.Security[id]
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "users", id, map[string]any{"phone": user.Phone, "password_hash": projection.Credentials[id].Hash, "nickname": user.Nickname, "avatar_url": user.AvatarURL, "bio": user.Bio, "role": user.Role, "status": user.Status, "kid_mode": user.KidMode, "minor": user.Minor, "organization_id": nullableValue(user.OrganizationID), "agreement_version": user.AgreementVersion, "agreement_accepted_at": user.AgreementAcceptedAt, "preferred_content_language": firstValue(user.PreferredContentLanguage, "zh-CN"), "last_login_at": user.LastLoginAt, "created_at": user.CreatedAt, "updated_at": user.UpdatedAt, "password_change_required": security.PasswordChangeRequired, "failed_login_attempts": security.FailedLoginAttempts, "locked_until": security.LockedUntil, "deleted_at": security.DeletedAt})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO users(id,phone,password_hash,nickname,avatar_url,bio,role,status,kid_mode,minor,organization_id,agreement_version,agreement_accepted_at,preferred_content_language,last_login_at,created_at,updated_at,password_change_required,failed_login_attempts,locked_until,deleted_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
			ON CONFLICT(id) DO UPDATE SET phone=EXCLUDED.phone,password_hash=EXCLUDED.password_hash,nickname=EXCLUDED.nickname,avatar_url=EXCLUDED.avatar_url,bio=EXCLUDED.bio,role=EXCLUDED.role,status=EXCLUDED.status,kid_mode=EXCLUDED.kid_mode,minor=EXCLUDED.minor,organization_id=EXCLUDED.organization_id,agreement_version=EXCLUDED.agreement_version,agreement_accepted_at=EXCLUDED.agreement_accepted_at,preferred_content_language=EXCLUDED.preferred_content_language,last_login_at=EXCLUDED.last_login_at,updated_at=EXCLUDED.updated_at,password_change_required=EXCLUDED.password_change_required,failed_login_attempts=EXCLUDED.failed_login_attempts,locked_until=EXCLUDED.locked_until,deleted_at=EXCLUDED.deleted_at`, id, user.Phone, projection.Credentials[id].Hash, user.Nickname, user.AvatarURL, user.Bio, user.Role, user.Status, user.KidMode, user.Minor, user.OrganizationID, user.AgreementVersion, user.AgreementAcceptedAt, firstValue(user.PreferredContentLanguage, "zh-CN"), user.LastLoginAt, user.CreatedAt, user.UpdatedAt, security.PasswordChangeRequired, security.FailedLoginAttempts, security.LockedUntil, security.DeletedAt); err != nil {
			return fmt.Errorf("materialize editor owner: %w", err)
		}
	}
	for _, id := range sortedIDs(projection.Series) {
		series := projection.Series[id]
		if series == nil || series.ID != id || projection.Users[series.OwnerID] == nil {
			return errors.New("editor projection has invalid series")
		}
		if !initial && projectionEqual(series, previous.Series[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, series.OwnerID, projection.Users[series.OwnerID].OrganizationID); err != nil {
			return err
		}
		tags, _ := json.Marshal(series.Tags)
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "series", id, map[string]any{"owner_id": series.OwnerID, "title": series.Title, "description": series.Description, "cover_url": series.CoverURL, "tags": series.Tags, "status": firstValue(series.Status, "draft"), "created_at": series.CreatedAt, "updated_at": series.UpdatedAt})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		command, err := tx.Exec(ctx, `INSERT INTO series(id,owner_id,title,description,cover_url,tags,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9) ON CONFLICT(id) DO UPDATE SET title=EXCLUDED.title,description=EXCLUDED.description,cover_url=EXCLUDED.cover_url,tags=EXCLUDED.tags,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at WHERE series.owner_id=EXCLUDED.owner_id`, id, series.OwnerID, series.Title, series.Description, series.CoverURL, string(tags), firstValue(series.Status, "draft"), series.CreatedAt, series.UpdatedAt)
		if err != nil {
			return fmt.Errorf("materialize editor series: %w", err)
		}
		if command.RowsAffected() != 1 {
			return errors.New("editor series belongs to another owner")
		}
	}
	for _, id := range sortedIDs(projection.Works) {
		work := projection.Works[id]
		if !initial && projectionEqual(work, previous.Works[id]) {
			continue
		}
		owner := projection.Users[work.OwnerID]
		if work.SeriesID != "" && (projection.Series[work.SeriesID] == nil || projection.Series[work.SeriesID].OwnerID != work.OwnerID) {
			return errors.New("editor work references another owner's series")
		}
		if err := setOwnerContext(ctx, tx, work.OwnerID, owner.OrganizationID); err != nil {
			return err
		}
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "works", id, map[string]any{"owner_id": work.OwnerID, "type": work.Type, "title": work.Title, "subtitle": work.Subtitle, "cover_url": work.CoverURL, "style": work.Style, "ratio": firstValue(work.Ratio, "4:3"), "language": firstValue(work.Language, "zh-CN"), "age_range": work.AgeRange, "tags": work.Tags, "status": work.Status, "series_id": nullableValue(work.SeriesID), "page_count": work.PageCount, "like_count": work.LikeCount, "favorite_count": work.FavoriteCount, "view_count": work.ViewCount, "published_at": work.PublishedAt, "created_at": work.CreatedAt, "updated_at": work.UpdatedAt, "deleted_at": work.DeletedAt})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		tags, _ := json.Marshal(work.Tags)
		command, err := tx.Exec(ctx, `INSERT INTO works(id,owner_id,type,title,subtitle,cover_url,style,ratio,language,age_range,tags,status,series_id,page_count,like_count,favorite_count,view_count,published_at,created_at,updated_at,deleted_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12,NULLIF($13,''),$14,$15,$16,$17,$18,$19,$20,$21)
			ON CONFLICT(id) DO UPDATE SET title=EXCLUDED.title,subtitle=EXCLUDED.subtitle,cover_url=EXCLUDED.cover_url,style=EXCLUDED.style,ratio=EXCLUDED.ratio,language=EXCLUDED.language,age_range=EXCLUDED.age_range,tags=EXCLUDED.tags,status=EXCLUDED.status,series_id=EXCLUDED.series_id,page_count=EXCLUDED.page_count,like_count=EXCLUDED.like_count,favorite_count=EXCLUDED.favorite_count,view_count=EXCLUDED.view_count,published_at=EXCLUDED.published_at,updated_at=EXCLUDED.updated_at,deleted_at=EXCLUDED.deleted_at WHERE works.owner_id=EXCLUDED.owner_id`, id, work.OwnerID, work.Type, work.Title, work.Subtitle, work.CoverURL, work.Style, firstValue(work.Ratio, "4:3"), firstValue(work.Language, "zh-CN"), work.AgeRange, string(tags), work.Status, work.SeriesID, work.PageCount, work.LikeCount, work.FavoriteCount, work.ViewCount, work.PublishedAt, work.CreatedAt, work.UpdatedAt, work.DeletedAt)
		if err != nil {
			return fmt.Errorf("materialize editor work: %w", err)
		}
		if command.RowsAffected() != 1 {
			return errors.New("editor work belongs to another owner")
		}
	}
	for _, id := range sortedIDs(projection.Documents) {
		document := projection.Documents[id]
		work := projection.Works[id]
		if !initial && projectionEqual(document, previous.Documents[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, work.OwnerID, projection.Users[work.OwnerID].OrganizationID); err != nil {
			return err
		}
		body, err := json.Marshal(document)
		if err != nil {
			return err
		}
		var currentRevision int64
		var currentBody []byte
		var currentSchema int
		var currentUpdater string
		var currentUpdatedAt time.Time
		err = tx.QueryRow(ctx, "SELECT revision,document,schema_version,COALESCE(updated_by,''),updated_at FROM editor_documents WHERE work_id=$1 FOR UPDATE", id).Scan(&currentRevision, &currentBody, &currentSchema, &currentUpdater, &currentUpdatedAt)
		if err == nil && initial {
			if currentRevision != document.Revision || !jsonEqual(currentBody, body) || currentSchema != document.SchemaVersion || currentUpdater != work.OwnerID || !currentUpdatedAt.Equal(document.UpdatedAt.Truncate(time.Microsecond)) {
				return errors.New("existing editor document differs from the initial compatibility snapshot")
			}
			continue
		}
		if err == nil && (currentRevision > document.Revision || currentRevision == document.Revision && !jsonEqual(currentBody, body)) {
			return &editor.RevisionConflictError{Current: currentRevision}
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO editor_documents(work_id,schema_version,revision,document,updated_by,updated_at) VALUES($1,$2,$3,$4::jsonb,$5,$6) ON CONFLICT(work_id) DO UPDATE SET schema_version=EXCLUDED.schema_version,revision=EXCLUDED.revision,document=EXCLUDED.document,updated_by=EXCLUDED.updated_by,updated_at=EXCLUDED.updated_at`, id, document.SchemaVersion, document.Revision, string(body), work.OwnerID, document.UpdatedAt); err != nil {
			return fmt.Errorf("materialize editor document: %w", err)
		}
	}
	for _, workID := range sortedIDs(projection.Revisions) {
		if !initial && projectionEqual(projection.Revisions[workID], previous.Revisions[workID]) {
			continue
		}
		work := projection.Works[workID]
		if err := setOwnerContext(ctx, tx, work.OwnerID, projection.Users[work.OwnerID].OrganizationID); err != nil {
			return err
		}
		for _, revision := range projection.Revisions[workID] {
			body, err := json.Marshal(revision.Document)
			if err != nil {
				return err
			}
			var existing []byte
			var existingWork, existingLabel, existingCreator string
			var existingRevision int64
			var existingSchema int
			var existingAutomatic bool
			var existingCreated time.Time
			err = tx.QueryRow(ctx, "SELECT document,work_id,revision,label,automatic,schema_version,created_by,created_at FROM editor_revisions WHERE id=$1", revision.ID).Scan(&existing, &existingWork, &existingRevision, &existingLabel, &existingAutomatic, &existingSchema, &existingCreator, &existingCreated)
			if err == nil {
				if !jsonEqual(existing, body) || existingWork != workID || existingRevision != revision.Revision || existingLabel != revision.Label || existingAutomatic != revision.Automatic || existingSchema != revision.Document.SchemaVersion || existingCreator != work.OwnerID || !existingCreated.Equal(revision.CreatedAt.Truncate(time.Microsecond)) {
					return errors.New("immutable editor history differs from compatibility snapshot")
				}
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,label,automatic,schema_version,document,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9)`, revision.ID, workID, revision.Revision, revision.Label, revision.Automatic, revision.Document.SchemaVersion, string(body), work.OwnerID, revision.CreatedAt); err != nil {
				return fmt.Errorf("materialize editor history: %w", err)
			}
		}
	}
	return nil
}

func firstValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func syncEditorRemovals(ctx context.Context, tx pgx.Tx, previousPayload, payload []byte, commands, publications bool) error {
	if len(previousPayload) == 0 {
		return nil
	}
	var previous, current editorProjection
	if err := json.Unmarshal(previousPayload, &previous); err != nil {
		return err
	}
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	for _, id := range sortedIDs(previous.Works) {
		work := previous.Works[id]
		if work == nil || current.Works[id] != nil {
			continue
		}
		if err := setOwnerContext(ctx, tx, work.OwnerID, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_purge_work',$1,true)`, id); err != nil {
			return err
		}
		tables := []string{"editor_save_receipts", "editor_revisions", "editor_documents"}
		if commands {
			tables = append([]string{"editor_command_receipts"}, tables...)
		}
		if publications {
			tables = append([]string{"publication_command_receipts"}, tables...)
		}
		for _, table := range tables {
			if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE work_id=$1", id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM works WHERE id=$1 AND owner_id=$2", id, work.OwnerID); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(previous.Documents) {
		if current.Documents[id] != nil || current.Works[id] == nil {
			continue
		}
		work := current.Works[id]
		if err := setOwnerContext(ctx, tx, work.OwnerID, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM editor_documents WHERE work_id=$1", id); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(previous.Series) {
		series := previous.Series[id]
		if current.Series[id] != nil || series == nil {
			continue
		}
		if err := setOwnerContext(ctx, tx, series.OwnerID, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM series WHERE id=$1 AND owner_id=$2", id, series.OwnerID); err != nil {
			return err
		}
	}
	return nil
}
func jsonEqual(left, right []byte) bool {
	var a, b any
	if json.Unmarshal(left, &a) != nil || json.Unmarshal(right, &b) != nil {
		return false
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func projectionEqual(left, right any) bool {
	a, err := json.Marshal(left)
	if err != nil {
		return false
	}
	b, err := json.Marshal(right)
	return err == nil && string(a) == string(b)
}

func nullableValue(value string) any {
	if value == "" {
		return nil
	}
	return value
}
func existingProjectionRow(ctx context.Context, tx pgx.Tx, table, id string, expected map[string]any) (bool, error) {
	return existingProjectionRowByKey(ctx, tx, table, "id", id, expected)
}

func existingProjectionRowByKey(ctx context.Context, tx pgx.Tx, table, key, id string, expected map[string]any) (bool, error) {
	var body []byte
	if err := tx.QueryRow(ctx, "SELECT to_jsonb(source) FROM "+table+" source WHERE "+key+"=$1", id).Scan(&body); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	var existing map[string]any
	if err := json.Unmarshal(body, &existing); err != nil {
		return false, err
	}
	if err := validateSourceTimestampFields(table, existing, expected); err != nil {
		return false, err
	}
	if err := compareProjectionFields(table, existing, expected); err != nil {
		return false, err
	}
	return true, nil
}

func compareProjectionFields(table string, existing map[string]any, expected map[string]any) error {
	for key, value := range expected {
		if timestamp, ok := value.(time.Time); ok {
			actual, ok := existing[key].(string)
			parsed, err := time.Parse(time.RFC3339Nano, actual)
			if !ok || err != nil || !parsed.Equal(timestamp.Truncate(time.Microsecond)) {
				return fmt.Errorf("existing %s.%s timestamp conflicts with compatibility snapshot", table, key)
			}
			continue
		}
		if timestamp, ok := value.(*time.Time); ok {
			if timestamp == nil {
				if existing[key] != nil {
					return fmt.Errorf("existing %s.%s timestamp conflicts with compatibility snapshot", table, key)
				}
			} else {
				actual, ok := existing[key].(string)
				parsed, err := time.Parse(time.RFC3339Nano, actual)
				if !ok || err != nil || !parsed.Equal(timestamp.Truncate(time.Microsecond)) {
					return fmt.Errorf("existing %s.%s timestamp conflicts with compatibility snapshot", table, key)
				}
			}
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		var normalized any
		if err := json.Unmarshal(encoded, &normalized); err != nil {
			return err
		}
		if !reflect.DeepEqual(existing[key], normalized) {
			return fmt.Errorf("existing %s data conflicts with compatibility snapshot", table)
		}
	}
	return nil
}

func (s *StateStore) LoadDocument(ctx context.Context, ownerID, workID string) (*editor.Document, error) {
	var result editor.Document
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		var body []byte
		if err := tx.QueryRow(ctx, "SELECT document FROM editor_documents WHERE work_id=$1", workID).Scan(&body); err != nil {
			return err
		}
		return json.Unmarshal(body, &result)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("编辑器文档不存在")
	}
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *StateStore) LoadRevisions(ctx context.Context, ownerID, workID string) ([]editor.Revision, error) {
	result := []editor.Revision{}
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT id,revision,label,automatic,document,created_at FROM editor_revisions WHERE work_id=$1 ORDER BY created_at DESC,id DESC", workID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var revision editor.Revision
			var body []byte
			if err := rows.Scan(&revision.ID, &revision.Revision, &revision.Label, &revision.Automatic, &body, &revision.CreatedAt); err != nil {
				return err
			}
			revision.WorkID = workID
			revision.CreatedAt = revision.CreatedAt.UTC()
			if err := json.Unmarshal(body, &revision.Document); err != nil {
				return err
			}
			result = append(result, revision)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) LoadSaveReceipt(ctx context.Context, ownerID, workID, key string) (*editor.SaveResult, error) {
	var result editor.SaveResult
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT document_revision,updated_at FROM editor_save_receipts WHERE work_id=$1 AND owner_id=$2 AND request_key=$3", workID, ownerID, key).Scan(&result.Revision, &result.UpdatedAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	result.UpdatedAt = result.UpdatedAt.UTC()
	return &result, nil
}

func (s *StateStore) readEditor(ctx context.Context, ownerID, workID string, fn func(pgx.Tx) error) error {
	if ownerID == "" || workID == "" {
		return apperr.NotFound("作品不存在")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := setOwnerContext(ctx, tx, ownerID, ""); err != nil {
		return err
	}
	var organizationID string
	var status string
	if err := tx.QueryRow(ctx, "SELECT COALESCE(organization_id,''),status FROM users WHERE id=$1 AND deleted_at IS NULL", ownerID).Scan(&organizationID, &status); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read editor owner: %w", err)
		}
		return apperr.NotFound("作品作者不可用")
	}
	if status != identity.StatusActive {
		return apperr.NotFound("作品作者不可用")
	}
	if err := setOwnerContext(ctx, tx, ownerID, organizationID); err != nil {
		return err
	}
	var actualOwner string
	if err := tx.QueryRow(ctx, "SELECT owner_id FROM works WHERE id=$1 AND deleted_at IS NULL", workID).Scan(&actualOwner); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read editor work ownership: %w", err)
		}
		return apperr.NotFound("作品不存在")
	}
	if actualOwner != ownerID {
		return apperr.Forbidden("无权访问该作品")
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *StateStore) SaveEditorState(ctx context.Context, version int, payload []byte, receipt editor.SaveReceipt) error {
	return s.saveState(ctx, version, payload, &receipt)
}

func insertEditorReceipt(ctx context.Context, tx pgx.Tx, receipt *editor.SaveReceipt) error {
	if receipt == nil {
		return nil
	}
	if len(receipt.RequestKey) != 64 || receipt.OwnerID == "" || receipt.WorkID == "" || receipt.Result.Revision < 1 {
		return errors.New("editor save receipt invalid")
	}
	if err := setOwnerContext(ctx, tx, receipt.OwnerID, ""); err != nil {
		return err
	}
	command, err := tx.Exec(ctx, `INSERT INTO editor_save_receipts(work_id,owner_id,request_key,document_revision,updated_at)
		SELECT works.id,works.owner_id,$3,editor_documents.revision,editor_documents.updated_at FROM works JOIN editor_documents ON editor_documents.work_id=works.id
		WHERE works.id=$1 AND works.owner_id=$2 AND editor_documents.revision=$4 AND editor_documents.updated_at=$5`, receipt.WorkID, receipt.OwnerID, receipt.RequestKey, receipt.Result.Revision, receipt.Result.UpdatedAt.Truncate(time.Microsecond))
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("editor receipt does not match committed candidate document")
	}
	return nil
}

func (s *StateStore) InitializeEditorProjection(ctx context.Context, version int, payload []byte) error {
	versions, _, _, err := readProjectionVersions(ctx, s.pool, false)
	if err != nil {
		return err
	}
	if versions.ready() {
		if versions.Generation == 1 {
			return nil
		}
		var generation generationProjection
		if json.Unmarshal(payload, &generation) != nil {
			return errors.New("generation snapshot is invalid")
		}
		if generation.Accounts == nil && generation.Jobs == nil && generation.Providers == nil {
			return nil
		}
	}
	return s.Save(ctx, version, payload)
}
