package database

import (
	"context"
	"errors"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func (s *StateStore) LoadUserLedger(ctx context.Context, actor identity.Actor, entryType string) ([]billing.LedgerEntry, error) {
	var result []billing.LedgerEntry
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		var err error
		result, err = queryDomainRows[billing.LedgerEntry](ctx, tx, `SELECT to_jsonb(l) FROM point_ledger l WHERE user_id=$1 AND ($2='' OR $2='all' OR type=$2) ORDER BY ledger_order DESC NULLS LAST,created_at DESC,id DESC LIMIT 100`, nil, actor.UserID, entryType)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminLedger(ctx context.Context, actor identity.Actor, userID string, page int) (*billing.LedgerPage, error) {
	result := &billing.LedgerPage{}
	err := s.readPlatform(ctx, actor, "billing", "billing.read", func(tx pgx.Tx, _ identity.Admin) error {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(a) FROM point_accounts a WHERE user_id=$1`, userID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("积分账户不存在")
		} else if err != nil {
			return err
		}
		account, err := decodeDomainRow[billing.Account](body, nil)
		if err != nil {
			return err
		}
		result.Account = account
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM point_ledger WHERE user_id=$1`, userID).Scan(&result.Total); err != nil {
			return err
		}
		var start, end int
		result.Page, result.PageSize, start, end = community.PageBounds(result.Total, page, 50)
		result.Items, err = queryDomainRows[billing.LedgerEntry](ctx, tx, `SELECT to_jsonb(l) FROM point_ledger l WHERE user_id=$1 ORDER BY ledger_order DESC NULLS LAST,created_at DESC,id DESC LIMIT $2 OFFSET $3`, nil, userID, end-start, start)
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminInvites(ctx context.Context, actor identity.Actor, status string) ([]billing.Invite, error) {
	var result []billing.Invite
	err := s.readPlatform(ctx, actor, "billing", "users.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[billing.Invite](ctx, tx, `SELECT to_jsonb(i) FROM invites i WHERE $1='' OR $1='all' OR status=$1`, nil, status)
		if err == nil {
			billing.SortInvites(result)
		}
		return err
	})
	return result, err
}

func (s *StateStore) LoadInviteSummary(ctx context.Context, actor identity.Actor) (*billing.InviteSummary, error) {
	result := &billing.InviteSummary{RewardRule: "好友注册成功，双方各得 50 积分"}
	err := s.readUser(ctx, actor, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(invite_code,'') FROM users WHERE id=$1`, actor.UserID).Scan(&result.Code); err != nil {
			return err
		}
		var err error
		result.Invitees, err = queryDomainRows[billing.Invite](ctx, tx, `SELECT to_jsonb(i) FROM invites i WHERE inviter_id=$1`, nil, actor.UserID)
		if err != nil {
			return err
		}
		billing.SortInvites(result.Invitees)
		result.Total = len(result.Invitees)
		result.Earned, err = billing.InviteRewards(result.Invitees)
		return err
	})
	return result, err
}
