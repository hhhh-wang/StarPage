package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ community.InteractionRepository = (*StateStore)(nil)

func (s *StateStore) ApplyInteraction(ctx context.Context, actor identity.Actor, input community.Interaction, prepare community.PrepareComment) (*community.InteractionResult, error) {
	if actor.UserID == "" || actor.AdminID != "" {
		return nil, apperr.Unauthorized("请先登录用户账号")
	}
	cmd, err := input.Normalize()
	if err != nil {
		return nil, err
	}
	var result *community.InteractionResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		_, user, _, _, err := authorizeContentCommandActor(ctx, tx, actor, true)
		if err != nil {
			return nil, err
		}
		var workID, authorID string
		var now time.Time
		err = tx.QueryRow(ctx, `SELECT work_id,author_id,clock_timestamp() FROM publications
			WHERE id=$1 AND status='published' AND NOT work_deleted FOR UPDATE`, cmd.PublicationID).Scan(&workID, &authorID, &now)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("作品不存在或已下架")
		}
		if err != nil {
			return nil, err
		}
		now = now.UTC()
		key := cmd.ReceiptKey(user.ID)
		if key != "" {
			result, err = readInteraction(ctx, tx, cmd, user.ID, key, now)
			if err != nil {
				return nil, err
			}
			if result != nil {
				return nil, syncInteractionWork(ctx, tx, workID, authorID, "", nil)
			}
		}
		var patches []compatibilityPatch
		result = &community.InteractionResult{}
		if cmd.Kind == "comment" {
			comment := prepare(user, cmd, now)
			if err := insertInteractionComment(ctx, tx, comment); err != nil {
				return nil, err
			}
			result.Comment = &comment
			patches = []compatibilityPatch{{Path: []string{"comments", cmd.PublicationID}, Value: []community.Comment{comment}, Append: true, CreateParent: true}}
		} else {
			result.Toggle, patches, err = updateInteraction(ctx, tx, cmd, user.ID, workID, now)
			if err != nil {
				return nil, err
			}
		}
		if key != "" {
			if err := saveInteraction(ctx, tx, cmd, user.ID, key, now, result.Receipt()); err != nil {
				return nil, err
			}
		}
		return patches, syncInteractionWork(ctx, tx, workID, authorID, cmd.Kind, result.Toggle)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func readInteraction(ctx context.Context, tx pgx.Tx, cmd community.Interaction, userID, key string, now time.Time) (*community.InteractionResult, error) {
	var receipt community.InteractionReceipt
	var digest string
	err := tx.QueryRow(ctx, `SELECT request_hash,response_body FROM idempotency_keys WHERE key=$1 AND actor_id=$2 AND expires_at>$3`, key, userID, now).Scan(&digest, &receipt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := cmd.CheckReplay(digest, receipt); err != nil {
		return nil, err
	}
	if cmd.Kind != "comment" {
		return &community.InteractionResult{Toggle: receipt.Toggle}, nil
	}
	rows, err := queryDomainRows[community.Comment](ctx, tx, `SELECT to_jsonb(c) FROM comments c WHERE id=$1 AND publication_id=$2 AND user_id=$3 AND status IN ('visible','pending')`, nil, receipt.CommentID, cmd.PublicationID, userID)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, apperr.NotFound("原留言已不可用")
	}
	return &community.InteractionResult{Comment: &rows[0]}, nil
}

func saveInteraction(ctx context.Context, tx pgx.Tx, cmd community.Interaction, userID, key string, now time.Time, receipt community.InteractionReceipt) error {
	if _, err := tx.Exec(ctx, `DELETE FROM idempotency_keys WHERE key IN
		(SELECT key FROM idempotency_keys WHERE key LIKE 'community:%' AND expires_at<=$1 ORDER BY expires_at LIMIT 32)
		OR (key=$2 AND expires_at<=$1)`, now, key); err != nil {
		return err
	}
	status := 200
	if cmd.Kind == "comment" {
		status = 201
	}
	_, err := tx.Exec(ctx, `INSERT INTO idempotency_keys(key,actor_id,endpoint,request_hash,response_status,response_body,expires_at,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, key, userID, "community."+cmd.Kind, cmd.Digest(), status, receipt, now.Add(community.InteractionRetention), now)
	return err
}

func insertInteractionComment(ctx context.Context, tx pgx.Tx, value community.Comment) error {
	_, err := tx.Exec(ctx, `INSERT INTO comments(id,publication_id,user_id,user_name,user_avatar,content,status,created_at,source_timestamps)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, value.ID, value.PublicationID, value.UserID, value.UserName, value.UserAvatar, value.Content, value.Status, value.CreatedAt, timestampsFromFields(map[string]any{"created_at": value.CreatedAt}))
	return err
}

// 作品受作者行级策略保护。只有从已锁定的公开快照读取的作者和作品可用于核对及同步计数。
func syncInteractionWork(ctx context.Context, tx pgx.Tx, workID, authorID, kind string, toggle *community.ToggleResult) error {
	if err := setOwnerContext(ctx, tx, authorID, ""); err != nil {
		return err
	}
	// 留言和原请求重放仅核对当前作品，不能把历史计数重新写入。
	query := `SELECT id FROM works WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL FOR SHARE`
	args := []any{workID, authorID}
	if toggle != nil {
		column := "like_count"
		if kind == "favorite" {
			column = "favorite_count"
		}
		query = `UPDATE works SET ` + column + `=$3 WHERE id=$1 AND owner_id=$2 AND deleted_at IS NULL`
		args = append(args, toggle.Count)
	}
	command, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return apperr.NotFound("作品不存在或已下架")
	}
	return nil
}

func updateInteraction(ctx context.Context, tx pgx.Tx, cmd community.Interaction, userID, workID string, now time.Time) (*community.ToggleResult, []compatibilityPatch, error) {
	table, column, field := "likes", "like_count", "likeCount"
	if cmd.Kind == "favorite" {
		table, column, field = "favorites", "favorite_count", "favoriteCount"
	}
	deleted, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE publication_id=$1 AND user_id=$2`, cmd.PublicationID, userID)
	if err != nil {
		return nil, nil, err
	}
	active := deleted.RowsAffected() == 0
	change := -1
	member := compatibilityPatch{Path: []string{table, cmd.PublicationID, userID}, Delete: !active}
	if active {
		if _, err := tx.Exec(ctx, `INSERT INTO `+table+`(publication_id,user_id,created_at) VALUES($1,$2,$3)`, cmd.PublicationID, userID, now); err != nil {
			return nil, nil, err
		}
		change = 1
		member.Value, member.CreateParent = now, true
	}
	var count int64
	if err := tx.QueryRow(ctx, `UPDATE publications SET `+column+`=GREATEST(0,`+column+`+$2) WHERE id=$1 RETURNING `+column, cmd.PublicationID, change).Scan(&count); err != nil {
		return nil, nil, err
	}
	event, err := publicationUserEvent(ctx, tx, userID, cmd.Kind, cmd.PublicationID, now)
	if err != nil {
		return nil, nil, err
	}
	return &community.ToggleResult{Active: active, Count: count}, []compatibilityPatch{
		member, event,
		{Path: []string{"publications", cmd.PublicationID, field}, Value: count},
		{Path: []string{"works", workID, field}, Value: count},
	}, nil
}
