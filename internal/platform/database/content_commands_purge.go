package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func validateContentPurgeReferences(ctx context.Context, tx pgx.Tx, workID string) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.content_purge_work',$1,true)`, workID); err != nil {
		return err
	}
	checks := []struct{ query, message string }{
		{`SELECT EXISTS(SELECT 1 FROM generation_jobs WHERE work_id=$1 AND status IN ('queued','running'))`, "作品仍有执行中的任务，请处理后再删除"},
		{`SELECT EXISTS(SELECT 1 FROM print_orders WHERE work_id=$1)`, "作品关联实体订单，不能彻底删除"},
		{`SELECT EXISTS(SELECT 1 FROM notary_records WHERE work_id=$1)`, "作品关联存证记录，不能彻底删除"},
		{`SELECT EXISTS(SELECT 1 FROM submissions WHERE work_id=$1)`, "作品关联学生作业，请先处理作业引用"},
		{`SELECT EXISTS(SELECT 1 FROM activity_submissions WHERE work_id=$1)`, "作品关联参赛投稿，请先处理投稿引用"},
		{`SELECT EXISTS(SELECT 1 FROM org_exhibitions WHERE $1=ANY(work_ids))`, "作品关联校内展映，请先移除展映引用"},
	}
	for _, check := range checks {
		var referenced bool
		if err := tx.QueryRow(ctx, check.query, workID).Scan(&referenced); err != nil {
			return err
		}
		if referenced {
			return apperr.Conflict(check.message)
		}
	}
	return nil
}

func contentCompatibilityChildren(ctx context.Context, tx pgx.Tx, collection, field, id string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT entry.key FROM application_state a,LATERAL jsonb_each(COALESCE(NULLIF(a.payload->$2,'null'::jsonb),'{}'::jsonb)) entry WHERE a.id=$1 AND entry.value->>$3=$4 ORDER BY entry.key`, applicationStateID, collection, field, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []string{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		result = append(result, key)
	}
	return result, rows.Err()
}

func applyContentPurgeCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, user *identity.User, work *content.Work, input content.Command, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if work.DeletedAt == nil {
		return nil, nil, apperr.Conflict("请先将作品移入回收站")
	}
	if err := validateContentPurgeReferences(ctx, tx, work.ID); err != nil {
		return nil, nil, err
	}
	patches := []compatibilityPatch{}
	for _, name := range []string{"works", "books", "documents", "revisions", "videos", "cardSets"} {
		patches = append(patches, compatibilityPatch{Path: []string{name, work.ID}, Delete: true})
	}
	publicationIDs, revisionIDs, cardIDs := []string{}, []string{}, []string{}
	for _, target := range []struct {
		table, column string
		ids           *[]string
	}{{"publications", "id", &publicationIDs}, {"editor_revisions", "id", &revisionIDs}, {"cards", "id", &cardIDs}} {
		where := "work_id=$1"
		if target.table == "cards" {
			where = "set_id=$1"
		}
		rows, err := tx.Query(ctx, `SELECT `+pgx.Identifier{target.column}.Sanitize()+` FROM `+pgx.Identifier{target.table}.Sanitize()+` WHERE `+where+` ORDER BY `+pgx.Identifier{target.column}.Sanitize(), work.ID)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, nil, err
			}
			*target.ids = append(*target.ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
	}
	for _, target := range []struct{ collection, field string }{{"publications", "workId"}, {"reviews", "workId"}, {"cardsById", "setId"}, {"orgFeaturedWorks", "workId"}, {"editorCommands", "workId"}, {"publicationCommands", "workId"}} {
		keys, err := contentCompatibilityChildren(ctx, tx, target.collection, target.field, work.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, key := range keys {
			patches = append(patches, compatibilityPatch{Path: []string{target.collection, key}, Delete: true})
		}
	}
	for _, id := range publicationIDs {
		for _, name := range []string{"likes", "favorites", "comments"} {
			patches = append(patches, compatibilityPatch{Path: []string{name, id}, Delete: true})
		}
	}
	progress, err := contentPurgeReadingProgress(ctx, tx, publicationIDs)
	if err != nil {
		return nil, nil, err
	}
	patches = append(patches, progress...)
	for _, collection := range []string{"moderationCommands", "contentCommands"} {
		rows, err := tx.Query(ctx, `SELECT entry.key FROM application_state a,LATERAL jsonb_each(COALESCE(NULLIF(a.payload->$2,'null'::jsonb),'{}'::jsonb)) entry WHERE a.id=$1 AND COALESCE(entry.value->'workIds','[]'::jsonb) ? $3`, applicationStateID, collection, work.ID)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var key string
			if err := rows.Scan(&key); err != nil {
				rows.Close()
				return nil, nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{collection, key}, Delete: true})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.resource_removal','1',true),set_config('app.editor_purge_work',$1,true)`, work.ID); err != nil {
		return nil, nil, err
	}
	for _, statement := range []string{
		`DELETE FROM asset_references WHERE resource_type IN ('works','books','documents','editor_documents','revisions','videos','cardSets') AND resource_id=$1`,
		`DELETE FROM media_access_references WHERE source_type IN ('works','books','documents','videos','cardSets') AND source_id=$1`,
		`DELETE FROM org_featured_works WHERE work_id=$1`,
		`DELETE FROM publication_reviews WHERE work_id=$1`,
		`DELETE FROM content_command_receipts WHERE $1=ANY(work_ids)`,
		`DELETE FROM content_moderation_command_receipts WHERE $1=ANY(work_ids)`,
		`DELETE FROM publication_command_receipts WHERE work_id=$1`,
		`DELETE FROM editor_command_receipts WHERE work_id=$1`,
		`DELETE FROM editor_save_receipts WHERE work_id=$1`,
		`DELETE FROM editor_revisions WHERE work_id=$1`,
		`DELETE FROM editor_documents WHERE work_id=$1`,
		`DELETE FROM publications WHERE work_id=$1`,
		`DELETE FROM cards WHERE set_id=$1`,
		`DELETE FROM card_sets WHERE work_id=$1`,
		`DELETE FROM video_projects WHERE work_id=$1`,
	} {
		if _, err := tx.Exec(ctx, statement, work.ID); err != nil {
			return nil, nil, err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type IN ('editor_revisions','revisions') AND resource_id=ANY($1::text[]) OR resource_type IN ('cardsById','cards') AND resource_id=ANY($2::text[]) OR resource_type IN ('publications','publication_history') AND resource_id=ANY($3::text[])`, revisionIDs, cardIDs, publicationIDs); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type IN ('editor_history','revisions') AND source_id=ANY($1::text[]) OR source_type='cardsById' AND source_id=ANY($2::text[]) OR source_type IN ('publications','publication_history') AND source_id=ANY($3::text[])`, revisionIDs, cardIDs, publicationIDs); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM publication_reading_progress WHERE publication_id=ANY($1::text[])`, publicationIDs); err != nil {
		return nil, nil, err
	}
	command, err := tx.Exec(ctx, `DELETE FROM works WHERE id=$1 AND owner_id=$2`, work.ID, user.ID)
	if err != nil {
		return nil, nil, err
	}
	if command.RowsAffected() != 1 {
		return nil, nil, errors.New("purge target changed during content command")
	}
	if work.SeriesID != "" {
		series, err := readContentCommandSeries(ctx, tx, user.ID, work.SeriesID, true)
		if err != nil {
			return nil, nil, err
		}
		order := []string{}
		for _, id := range series.WorkOrder {
			if id != work.ID {
				order = append(order, id)
			}
		}
		series.WorkOrder, series.UpdatedAt = order, content.NextContentTime(series.UpdatedAt, now)
		if err := writeContentCommandSeries(ctx, tx, *series); err != nil {
			return nil, nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"series", series.ID}, Value: *series, CreateParent: true})
	}
	return &content.CommandResult{WorkID: work.ID, Changed: true, Purged: true, UpdatedAt: now}, patches, nil
}

func contentPurgeReadingProgress(ctx context.Context, tx pgx.Tx, publicationIDs []string) ([]compatibilityPatch, error) {
	if len(publicationIDs) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT entry.key,entry.value-$2::text[] FROM application_state a,LATERAL jsonb_each(COALESCE(NULLIF(a.payload->'readingProgress','null'::jsonb),'{}'::jsonb)) entry WHERE a.id=$1 AND entry.value ?| $2::text[] ORDER BY entry.key`, applicationStateID, publicationIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	patches := []compatibilityPatch{}
	for rows.Next() {
		var userID string
		var body json.RawMessage
		if err := rows.Scan(&userID, &body); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"readingProgress", userID}, Value: body})
	}
	return patches, rows.Err()
}

func contentReceiptResult(value content.StoredCommand) *content.CommandResult {
	body, _ := json.Marshal(value.CommandResult)
	var result content.CommandResult
	_ = json.Unmarshal(body, &result)
	return &result
}
