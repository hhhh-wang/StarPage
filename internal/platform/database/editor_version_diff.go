package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ editor.VersionDiffRepository = (*StateStore)(nil)

func (s *StateStore) LoadVersionDiff(ctx context.Context, actor identity.Actor, workID, versionID string) (*editor.VersionDiff, error) {
	var result *editor.VersionDiff
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_command_actor',$1,true),set_config('app.editor_command_work',$2,true)`, actor.UserID, workID); err != nil {
			return err
		}
		var owner string
		if err := tx.QueryRow(ctx, `SELECT owner_id FROM works WHERE id=$1 AND deleted_at IS NULL`, workID).Scan(&owner); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("作品不存在")
		} else if err != nil {
			return err
		}
		if owner != actor.UserID {
			return apperr.Forbidden("无权读取该作品")
		}
		current, err := readCommittedEditorDocument(ctx, tx, workID, false)
		if err != nil {
			return err
		}
		var target editor.Revision
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT id,work_id,revision,label,document FROM editor_revisions WHERE id=$1 AND work_id=$2`, versionID, workID).Scan(&target.ID, &target.WorkID, &target.Revision, &target.Label, &body); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("版本不存在")
		} else if err != nil {
			return err
		}
		if err := json.Unmarshal(body, &target.Document); err != nil {
			return err
		}
		result, err = editor.CompareVersion(current, target)
		return err
	})
	return result, err
}
