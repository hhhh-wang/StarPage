package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ content.Repository = (*StateStore)(nil)

const ownedWorkColumns = `w.id,w.owner_id,u.nickname,w.type,w.title,w.subtitle,w.cover_url,w.style,w.ratio,w.language,w.age_range,w.tags,w.status,COALESCE(w.series_id,''),w.page_count,w.like_count,w.favorite_count,w.view_count,w.created_at,w.updated_at,w.published_at,w.deleted_at,COALESCE(to_jsonb(w)->'source_timestamps','{}'::jsonb)`
const ownedSeriesColumns = `s.id,s.owner_id,s.title,s.description,s.cover_url,s.tags,s.status,s.featured,s.sort_order,s.work_order,s.created_at,s.updated_at,(SELECT count(*) FROM works w WHERE w.series_id=s.id AND w.owner_id=s.owner_id AND w.deleted_at IS NULL),COALESCE(to_jsonb(s)->'source_timestamps','{}'::jsonb)`

func scanOwnedWork(row pgx.Row) (content.Work, error) {
	var work content.Work
	var tags, timestamps []byte
	err := row.Scan(&work.ID, &work.OwnerID, &work.OwnerName, &work.Type, &work.Title, &work.Subtitle, &work.CoverURL, &work.Style, &work.Ratio, &work.Language, &work.AgeRange, &tags, &work.Status, &work.SeriesID, &work.PageCount, &work.LikeCount, &work.FavoriteCount, &work.ViewCount, &work.CreatedAt, &work.UpdatedAt, &work.PublishedAt, &work.DeletedAt, &timestamps)
	if err != nil {
		return work, err
	}
	err = json.Unmarshal(tags, &work.Tags)
	work.CreatedAt, work.UpdatedAt = work.CreatedAt.UTC(), work.UpdatedAt.UTC()
	if work.PublishedAt != nil {
		value := work.PublishedAt.UTC()
		work.PublishedAt = &value
	}
	if work.DeletedAt != nil {
		value := work.DeletedAt.UTC()
		work.DeletedAt = &value
	}
	if err == nil {
		err = restoreScannedTimestamps(timestamps, map[string]*time.Time{"created_at": &work.CreatedAt, "updated_at": &work.UpdatedAt, "published_at": work.PublishedAt, "deleted_at": work.DeletedAt})
	}
	return work, err
}

func scanOwnedSeries(row pgx.Row) (content.Series, error) {
	var series content.Series
	var tags, order, timestamps []byte
	err := row.Scan(&series.ID, &series.OwnerID, &series.Title, &series.Description, &series.CoverURL, &tags, &series.Status, &series.Featured, &series.Sort, &order, &series.CreatedAt, &series.UpdatedAt, &series.WorkCount, &timestamps)
	if err != nil {
		return series, err
	}
	if err := json.Unmarshal(tags, &series.Tags); err != nil {
		return series, err
	}
	err = json.Unmarshal(order, &series.WorkOrder)
	series.CreatedAt, series.UpdatedAt = series.CreatedAt.UTC(), series.UpdatedAt.UTC()
	if err == nil {
		err = restoreScannedTimestamps(timestamps, map[string]*time.Time{"created_at": &series.CreatedAt, "updated_at": &series.UpdatedAt})
	}
	return series, err
}

func loadOwnedSeries(ctx context.Context, tx pgx.Tx, ownerID string) ([]content.Series, error) {
	rows, err := tx.Query(ctx, "SELECT "+ownedSeriesColumns+" FROM series s WHERE s.owner_id=$1 AND s.deleted_at IS NULL ORDER BY s.updated_at DESC,s.id", ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]content.Series, 0)
	for rows.Next() {
		series, err := scanOwnedSeries(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, series)
	}
	return result, rows.Err()
}

func (s *StateStore) LoadOwnedWorks(ctx context.Context, ownerID string) ([]content.Work, []content.Series, error) {
	works, series := make([]content.Work, 0), make([]content.Series, 0)
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT "+ownedWorkColumns+" FROM works w JOIN users u ON u.id=w.owner_id WHERE w.owner_id=$1 ORDER BY w.updated_at DESC,w.id", ownerID)
		if err != nil {
			return err
		}
		for rows.Next() {
			work, err := scanOwnedWork(rows)
			if err != nil {
				rows.Close()
				return err
			}
			works = append(works, work)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		series, err = loadOwnedSeries(ctx, tx, ownerID)
		return err
	})
	return works, series, err
}

func (s *StateStore) LoadWork(ctx context.Context, ownerID, workID string) (*content.Work, error) {
	var work content.Work
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		var err error
		work, err = scanOwnedWork(tx.QueryRow(ctx, "SELECT "+ownedWorkColumns+" FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 AND w.owner_id=$2 AND w.deleted_at IS NULL", workID, ownerID))
		return err
	})
	if err != nil {
		return nil, err
	}
	return &work, nil
}

func (s *StateStore) LoadBook(ctx context.Context, ownerID, workID string) (*content.Book, error) {
	var book content.Book
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error { return loadBookInTx(ctx, tx, workID, &book) })
	if err != nil {
		return nil, err
	}
	return &book, nil
}

func loadBookInTx(ctx context.Context, tx pgx.Tx, workID string, book *content.Book) error {
	if err := tx.QueryRow(ctx, `SELECT work_id,step,theme,genre,age_range,language,perspective,word_target,deep_think,web_search,personification,story,synopsis,moral,story_version,updated_at FROM books WHERE work_id=$1`, workID).Scan(
		&book.WorkID, &book.Step, &book.Theme, &book.Genre, &book.AgeRange, &book.Language, &book.Perspective, &book.WordTarget, &book.DeepThink, &book.WebSearch, &book.Personification, &book.Story, &book.Synopsis, &book.Moral, &book.StoryVersion, &book.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("星页设定不存在")
		}
		return err
	}
	book.Characters, book.Shots = make([]content.Character, 0), make([]content.Shot, 0)
	book.UpdatedAt = book.UpdatedAt.UTC()
	rows, err := tx.Query(ctx, "SELECT id,source_library_id,name,category,role,age,gender,appearance,style,prompt,image_url,ref_image_url,actions,expressions,status,created_at FROM book_characters WHERE work_id=$1 ORDER BY sort_order,id", workID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var character content.Character
		var actions, expressions []byte
		if err := rows.Scan(&character.ID, &character.SourceLibraryID, &character.Name, &character.Category, &character.Role, &character.Age, &character.Gender, &character.Appearance, &character.Style, &character.Prompt, &character.ImageURL, &character.RefImageURL, &actions, &expressions, &character.Status, &character.CreatedAt); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(actions, &character.Actions); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal(expressions, &character.Expressions); err != nil {
			rows.Close()
			return err
		}
		character.CreatedAt = character.CreatedAt.UTC()
		book.Characters = append(book.Characters, character)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, "SELECT id,shot_index,act,title,description,narration,visual,COALESCE(page_id,''),status FROM book_shots WHERE work_id=$1 ORDER BY shot_index,id", workID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var shot content.Shot
		if err := rows.Scan(&shot.ID, &shot.Index, &shot.Act, &shot.Title, &shot.Description, &shot.Narration, &shot.Visual, &shot.PageID, &shot.Status); err != nil {
			return err
		}
		book.Shots = append(book.Shots, shot)
	}
	return rows.Err()
}

func (s *StateStore) LoadWorkState(ctx context.Context, ownerID, workID string) (*content.WorkState, error) {
	result := &content.WorkState{}
	err := s.readEditor(ctx, ownerID, workID, func(tx pgx.Tx) error {
		var err error
		result.Work, err = scanOwnedWork(tx.QueryRow(ctx, "SELECT "+ownedWorkColumns+" FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 AND w.owner_id=$2", workID, ownerID))
		if err != nil {
			return err
		}
		if result.Work.Type == content.WorkTypeBook {
			result.Book = &content.Book{}
			if err := loadBookInTx(ctx, tx, workID, result.Book); err != nil {
				return err
			}
		}
		var body []byte
		if err := tx.QueryRow(ctx, "SELECT document FROM editor_documents WHERE work_id=$1", workID).Scan(&body); err == nil {
			if err := json.Unmarshal(body, &result.Document); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) || result.Work.Type == content.WorkTypeBook {
			return err
		}
		if result.Work.Type == content.WorkTypeVideo {
			result.Video, err = loadVideoProjectInTx(ctx, tx, ownerID, workID)
			if err != nil {
				return err
			}
		}
		if result.Work.Type == content.WorkTypeCard {
			var initialized bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM card_sets WHERE work_id=$1 AND owner_id=$2)`, workID, ownerID).Scan(&initialized); err != nil {
				return err
			}
			if initialized {
				result.CardSet, err = loadCardProjectInTx(ctx, tx, ownerID, workID)
				if err != nil {
					return err
				}
			}
		}
		if result.Work.SeriesID != "" {
			series, err := scanOwnedSeries(tx.QueryRow(ctx, "SELECT "+ownedSeriesColumns+" FROM series s WHERE s.id=$1 AND s.owner_id=$2", result.Work.SeriesID, ownerID))
			if err != nil {
				return err
			}
			result.Series = &series
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) LoadSeries(ctx context.Context, ownerID string) ([]content.Series, error) {
	var series []content.Series
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var err error
		series, err = loadOwnedSeries(ctx, tx, ownerID)
		return err
	})
	return series, err
}

func (s *StateStore) LoadLibraryCharacters(ctx context.Context, ownerID string) ([]content.LibraryCharacter, error) {
	result := make([]content.LibraryCharacter, 0)
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT c.id,c.owner_id,c.name,c.category,c.role,c.age,c.gender,c.appearance,c.style,c.prompt,c.image_url,c.ref_image_url,c.actions,c.expressions,
		(SELECT count(DISTINCT bc.work_id) FROM book_characters bc JOIN works w ON w.id=bc.work_id WHERE w.owner_id=c.owner_id AND (bc.source_library_id=c.id OR bc.id=c.id)),
		c.version,c.created_at,c.updated_at FROM library_characters c WHERE c.owner_id=$1 ORDER BY c.created_at DESC,c.id`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var character content.LibraryCharacter
			var actions, expressions []byte
			if err := rows.Scan(&character.ID, &character.OwnerID, &character.Name, &character.Category, &character.Role, &character.Age, &character.Gender, &character.Appearance, &character.Style, &character.Prompt, &character.ImageURL, &character.RefImageURL, &actions, &expressions, &character.UseCount, &character.Version, &character.CreatedAt, &character.UpdatedAt); err != nil {
				return err
			}
			if err := json.Unmarshal(actions, &character.Actions); err != nil {
				return err
			}
			if err := json.Unmarshal(expressions, &character.Expressions); err != nil {
				return err
			}
			character.CreatedAt, character.UpdatedAt = character.CreatedAt.UTC(), character.UpdatedAt.UTC()
			result = append(result, character)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) LoadCharacterVersions(ctx context.Context, ownerID, characterID string) ([]content.CharacterVersion, error) {
	result := make([]content.CharacterVersion, 0)
	err := s.readOwnedContent(ctx, ownerID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM library_characters WHERE id=$1 AND owner_id=$2)", characterID, ownerID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return apperr.NotFound("角色不存在")
		}
		rows, err := tx.Query(ctx, "SELECT id,character_id,version,label,snapshot,created_at FROM library_character_versions WHERE character_id=$1 ORDER BY created_at DESC,id", characterID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var version content.CharacterVersion
			var snapshot []byte
			if err := rows.Scan(&version.ID, &version.CharacterID, &version.Version, &version.Label, &snapshot, &version.CreatedAt); err != nil {
				return err
			}
			if err := json.Unmarshal(snapshot, &version.Snapshot); err != nil {
				return err
			}
			if version.Snapshot.ID != characterID || version.Snapshot.OwnerID != ownerID || version.Snapshot.Version != version.Version {
				return errors.New("saved character history has invalid ownership or version")
			}
			version.CreatedAt = version.CreatedAt.UTC()
			result = append(result, version)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) readOwnedContent(ctx context.Context, ownerID string, fn func(pgx.Tx) error) error {
	if s == nil || s.pool == nil {
		return errors.New("content repository is not configured")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := setOwnerContext(ctx, tx, ownerID, ""); err != nil {
		return err
	}
	var organizationID, status string
	if err := tx.QueryRow(ctx, "SELECT COALESCE(organization_id,''),status FROM users WHERE id=$1 AND deleted_at IS NULL", ownerID).Scan(&organizationID, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("用户不存在")
		}
		return fmt.Errorf("read content owner: %w", err)
	}
	if status != identity.StatusActive {
		return apperr.NotFound("用户不可用")
	}
	if err := setOwnerContext(ctx, tx, ownerID, organizationID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
