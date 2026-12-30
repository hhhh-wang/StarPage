package database

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/jackc/pgx/v5"
)

func creativeGenerationSourceSchema(ctx context.Context, tx pgx.Tx) (bool, error) {
	var present bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='generation_jobs' AND column_name='creative_source_stamp')`).Scan(&present)
	return present, err
}

func supportsCreativeSource(job *ai.Job) bool {
	switch job.Capability {
	case ai.CapCard, ai.CapVideo:
		return job.WorkID != ""
	case ai.CapPageImage, ai.CapTTS:
		parameters, _ := job.Input["parameters"].(map[string]any)
		pageID, _ := parameters["pageId"].(string)
		return job.WorkID != "" && pageID != ""
	case ai.CapImageEdit:
		// 画布独立于作品，来源绑定作者已上传的原图和选区。
		return ai.UsesImageCanvas(jobToolForProjection(job))
	}
	return false
}

func prepareCreativeGenerationSource(ctx context.Context, tx pgx.Tx, job *ai.Job, initial, present bool) (string, error) {
	stamp := job.CreativeSourceStamp
	if stamp != "" {
		if !present || len(stamp) != 64 || strings.ToLower(stamp) != stamp || !supportsCreativeSource(job) {
			return "", errors.New("creative generation source evidence is invalid or its migration is unavailable")
		}
		if _, err := hex.DecodeString(stamp); err != nil {
			return "", errors.New("creative generation source evidence is invalid")
		}
	}
	if !present {
		return "", nil
	}
	var saved string
	err := tx.QueryRow(ctx, `SELECT creative_source_stamp FROM generation_jobs WHERE id=$1 FOR UPDATE`, job.ID).Scan(&saved)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if saved != stamp && (saved != "" || !initial) {
		return "", errors.New("original creative generation source cannot change or be inferred from current content")
	}
	return saved, nil
}

func writeCreativeGenerationSource(ctx context.Context, tx pgx.Tx, job *ai.Job, saved string, present bool) error {
	if !present || saved == job.CreativeSourceStamp {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.creative_generation_source_backfill','1',true)`); err != nil {
		return err
	}
	changed, err := tx.Exec(ctx, `UPDATE generation_jobs SET creative_source_stamp=$2 WHERE id=$1 AND creative_source_stamp=$3`, job.ID, job.CreativeSourceStamp, saved)
	if err != nil {
		return err
	}
	if changed.RowsAffected() != 1 {
		return errors.New("original creative generation source evidence changed")
	}
	_, err = tx.Exec(ctx, `SELECT set_config('app.creative_generation_source_backfill','',true)`)
	return err
}
