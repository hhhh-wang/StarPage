package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/jackc/pgx/v5"
)

type contentProjection struct {
	editorProjection
	Books             map[string]*content.Book               `json:"books"`
	Characters        map[string]*content.LibraryCharacter   `json:"characters"`
	CharacterVersions map[string][]*content.CharacterVersion `json:"characterVersions"`
}

func syncContentProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous contentProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return errors.New("content compatibility snapshot is invalid")
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return errors.New("previous content compatibility snapshot is invalid")
		}
	}
	if current.Works == nil && current.Series == nil && current.Books == nil && current.Characters == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.repository_projection','1',true)"); err != nil {
		return err
	}
	for id := range current.CharacterVersions {
		if current.Characters[id] == nil {
			return errors.New("library history references a missing character")
		}
	}
	if current.Books != nil {
		for id, work := range current.Works {
			if work.Type == content.WorkTypeBook && current.Books[id] == nil {
				return errors.New("starpage work is missing its creative settings")
			}
		}
	}
	for _, id := range sortedIDs(current.Series) {
		series := current.Series[id]
		if !initial && projectionEqual(series, previous.Series[id]) {
			continue
		}
		owner := current.Users[series.OwnerID]
		if owner == nil {
			return errors.New("content series owner is missing")
		}
		if err := setOwnerContext(ctx, tx, owner.ID, owner.OrganizationID); err != nil {
			return err
		}
		order, err := json.Marshal(series.WorkOrder)
		if err != nil {
			return err
		}
		if initial {
			var featured bool
			var sort int
			var savedOrder []byte
			if err := tx.QueryRow(ctx, "SELECT featured,sort_order,work_order FROM series WHERE id=$1", id).Scan(&featured, &sort, &savedOrder); err != nil {
				return err
			}
			defaults := !featured && sort == 0 && jsonEqual(savedOrder, []byte("[]"))
			if !defaults && (featured != series.Featured || sort != series.Sort || !jsonEqual(savedOrder, order)) {
				return errors.New("existing series arrangement differs from initial content snapshot")
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE series SET featured=$2,sort_order=$3,work_order=$4::jsonb WHERE id=$1 AND owner_id=$5", id, series.Featured, series.Sort, string(order), series.OwnerID); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Books) {
		book := current.Books[id]
		work := current.Works[id]
		if book == nil || book.WorkID != id || work == nil || work.Type != content.WorkTypeBook || current.Users[work.OwnerID] == nil {
			return errors.New("content book ownership or type is invalid")
		}
		if !initial && projectionEqual(book, previous.Books[id]) {
			continue
		}
		owner := current.Users[work.OwnerID]
		if err := setOwnerContext(ctx, tx, owner.ID, owner.OrganizationID); err != nil {
			return err
		}
		bookExists := false
		if initial {
			var err error
			bookExists, err = existingProjectionRowByKey(ctx, tx, "books", "work_id", id, map[string]any{
				"step": book.Step, "theme": book.Theme, "genre": book.Genre, "age_range": book.AgeRange, "language": book.Language,
				"perspective": book.Perspective, "word_target": book.WordTarget, "deep_think": book.DeepThink, "web_search": book.WebSearch,
				"personification": book.Personification, "story": book.Story, "synopsis": book.Synopsis, "moral": book.Moral,
				"story_version": book.StoryVersion, "updated_at": book.UpdatedAt,
			})
			if err != nil {
				return err
			}
		}
		if !bookExists {
			if _, err := tx.Exec(ctx, `INSERT INTO books(work_id,step,theme,genre,age_range,language,perspective,word_target,deep_think,web_search,personification,story,synopsis,moral,story_version,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
			ON CONFLICT(work_id) DO UPDATE SET step=EXCLUDED.step,theme=EXCLUDED.theme,genre=EXCLUDED.genre,age_range=EXCLUDED.age_range,language=EXCLUDED.language,perspective=EXCLUDED.perspective,word_target=EXCLUDED.word_target,deep_think=EXCLUDED.deep_think,web_search=EXCLUDED.web_search,personification=EXCLUDED.personification,story=EXCLUDED.story,synopsis=EXCLUDED.synopsis,moral=EXCLUDED.moral,story_version=EXCLUDED.story_version,updated_at=EXCLUDED.updated_at`,
				id, book.Step, book.Theme, book.Genre, book.AgeRange, book.Language, book.Perspective, book.WordTarget, book.DeepThink, book.WebSearch, book.Personification, book.Story, book.Synopsis, book.Moral, book.StoryVersion, book.UpdatedAt); err != nil {
				return fmt.Errorf("save content book: %w", err)
			}
		}
		if err := syncBookCharacters(ctx, tx, book, initial); err != nil {
			return err
		}
		if err := syncBookShots(ctx, tx, book, initial); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Characters) {
		character := current.Characters[id]
		if character == nil || character.ID != id || current.Users[character.OwnerID] == nil {
			return errors.New("library character ownership is invalid")
		}
		owner := current.Users[character.OwnerID]
		if err := setOwnerContext(ctx, tx, owner.ID, owner.OrganizationID); err != nil {
			return err
		}
		if initial || !projectionEqual(character, previous.Characters[id]) {
			if err := syncLibraryCharacter(ctx, tx, character, initial); err != nil {
				return err
			}
		}
		if initial || !projectionEqual(current.CharacterVersions[id], previous.CharacterVersions[id]) {
			if err := syncLibraryVersions(ctx, tx, character, current.CharacterVersions[id]); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(previous.Characters) {
		if current.Characters[id] != nil {
			continue
		}
		character := previous.Characters[id]
		if character == nil {
			return errors.New("previous library character ownership is invalid")
		}
		if err := setOwnerContext(ctx, tx, character.OwnerID, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM library_characters WHERE id=$1 AND owner_id=$2", id, character.OwnerID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE application_state SET content_projection_version=1 WHERE id=$1", applicationStateID); err != nil {
		return err
	}
	return nil
}

func syncBookCharacters(ctx context.Context, tx pgx.Tx, book *content.Book, initial bool) error {
	ids, seen := make([]string, 0, len(book.Characters)), map[string]bool{}
	for index, character := range book.Characters {
		if character.ID == "" || seen[character.ID] {
			return errors.New("book has empty or repeated character id")
		}
		seen[character.ID] = true
		ids = append(ids, character.ID)
		actions, _ := json.Marshal(character.Actions)
		expressions, _ := json.Marshal(character.Expressions)
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "book_characters", character.ID, map[string]any{
				"work_id": book.WorkID, "name": character.Name, "category": character.Category, "role": character.Role, "age": character.Age,
				"gender": character.Gender, "appearance": character.Appearance, "style": character.Style, "prompt": character.Prompt,
				"image_url": character.ImageURL, "ref_image_url": character.RefImageURL, "status": character.Status,
				"source_library_id": character.SourceLibraryID, "sort_order": index, "created_at": character.CreatedAt,
			})
			if err != nil {
				return err
			}
			if matches {
				var savedActions, savedExpressions []byte
				if err := tx.QueryRow(ctx, "SELECT actions,expressions FROM book_characters WHERE id=$1", character.ID).Scan(&savedActions, &savedExpressions); err != nil {
					return err
				}
				if !jsonEqual(savedActions, []byte("[]")) && !jsonEqual(savedActions, actions) || !jsonEqual(savedExpressions, []byte("[]")) && !jsonEqual(savedExpressions, expressions) {
					return errors.New("initial character actions differ from saved SQL fields")
				}
				if _, err := tx.Exec(ctx, "UPDATE book_characters SET actions=$2::jsonb,expressions=$3::jsonb WHERE id=$1", character.ID, string(actions), string(expressions)); err != nil {
					return err
				}
				continue
			}
		}
		command, err := tx.Exec(ctx, `INSERT INTO book_characters(id,work_id,name,category,role,age,gender,appearance,style,prompt,image_url,ref_image_url,status,source_library_id,actions,expressions,sort_order,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,$16::jsonb,$17,$18,$19)
			ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,category=EXCLUDED.category,role=EXCLUDED.role,age=EXCLUDED.age,gender=EXCLUDED.gender,appearance=EXCLUDED.appearance,style=EXCLUDED.style,prompt=EXCLUDED.prompt,image_url=EXCLUDED.image_url,ref_image_url=EXCLUDED.ref_image_url,status=EXCLUDED.status,source_library_id=EXCLUDED.source_library_id,actions=EXCLUDED.actions,expressions=EXCLUDED.expressions,sort_order=EXCLUDED.sort_order,updated_at=EXCLUDED.updated_at WHERE book_characters.work_id=EXCLUDED.work_id`,
			character.ID, book.WorkID, character.Name, character.Category, character.Role, character.Age, character.Gender, character.Appearance, character.Style, character.Prompt, character.ImageURL, character.RefImageURL, character.Status, character.SourceLibraryID, string(actions), string(expressions), index, character.CreatedAt, book.UpdatedAt)
		if err != nil {
			return fmt.Errorf("save book character: %w", err)
		}
		if command.RowsAffected() != 1 {
			return errors.New("book character belongs to another work")
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM book_characters WHERE work_id=$1 AND NOT(id=ANY($2::text[])))", book.WorkID, ids).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial book snapshot omits existing character rows")
		}
		return nil
	}
	if _, err := tx.Exec(ctx, "DELETE FROM book_characters WHERE work_id=$1 AND NOT(id=ANY($2::text[]))", book.WorkID, ids); err != nil {
		return err
	}
	return nil
}

func syncBookShots(ctx context.Context, tx pgx.Tx, book *content.Book, initial bool) error {
	ids, seen := make([]string, 0, len(book.Shots)), map[string]bool{}
	// 同一事务内可以交换分镜顺序，唯一性在提交时检查，失败时恢复全部旧行。
	if _, err := tx.Exec(ctx, "SET CONSTRAINTS book_shots_work_id_shot_index_key DEFERRED"); err != nil {
		return err
	}
	for index, shot := range book.Shots {
		if shot.ID == "" || seen[shot.ID] || shot.Index != index+1 {
			return errors.New("book has invalid storyboard ids or order")
		}
		seen[shot.ID] = true
		ids = append(ids, shot.ID)
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "book_shots", shot.ID, map[string]any{"work_id": book.WorkID, "shot_index": shot.Index, "act": shot.Act, "title": shot.Title, "description": shot.Description, "narration": shot.Narration, "visual": shot.Visual, "page_id": nullableValue(shot.PageID), "status": shot.Status})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		command, err := tx.Exec(ctx, `INSERT INTO book_shots(id,work_id,shot_index,act,title,description,narration,visual,page_id,status,created_at,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10,$11,$11)
			ON CONFLICT(id) DO UPDATE SET shot_index=EXCLUDED.shot_index,act=EXCLUDED.act,title=EXCLUDED.title,description=EXCLUDED.description,narration=EXCLUDED.narration,visual=EXCLUDED.visual,page_id=EXCLUDED.page_id,status=EXCLUDED.status,updated_at=EXCLUDED.updated_at WHERE book_shots.work_id=EXCLUDED.work_id`,
			shot.ID, book.WorkID, shot.Index, shot.Act, shot.Title, shot.Description, shot.Narration, shot.Visual, shot.PageID, shot.Status, book.UpdatedAt)
		if err != nil {
			return fmt.Errorf("save book storyboard: %w", err)
		}
		if command.RowsAffected() != 1 {
			return errors.New("book storyboard belongs to another work")
		}
	}
	if initial {
		var extra bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM book_shots WHERE work_id=$1 AND NOT(id=ANY($2::text[])))", book.WorkID, ids).Scan(&extra); err != nil {
			return err
		}
		if extra {
			return errors.New("initial book snapshot omits existing storyboard rows")
		}
		return nil
	}
	_, err := tx.Exec(ctx, "DELETE FROM book_shots WHERE work_id=$1 AND NOT(id=ANY($2::text[]))", book.WorkID, ids)
	return err
}

func syncLibraryCharacter(ctx context.Context, tx pgx.Tx, character *content.LibraryCharacter, initial bool) error {
	actions, _ := json.Marshal(character.Actions)
	expressions, _ := json.Marshal(character.Expressions)
	available, err := libraryCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	if initial {
		matches, err := existingProjectionRow(ctx, tx, "library_characters", character.ID, map[string]any{
			"owner_id": character.OwnerID, "name": character.Name, "category": character.Category, "role": character.Role, "age": character.Age,
			"gender": character.Gender, "appearance": character.Appearance, "style": character.Style, "prompt": character.Prompt,
			"image_url": character.ImageURL, "ref_image_url": character.RefImageURL, "actions": character.Actions, "expressions": character.Expressions,
			"use_count": character.UseCount, "version": character.Version, "created_at": character.CreatedAt, "updated_at": character.UpdatedAt,
		})
		if err != nil {
			return err
		}
		if matches {
			return nil
		}
	}
	columns, placeholders, update := "", "", ""
	args := []any{character.ID, character.OwnerID, character.Name, character.Category, character.Role, character.Age, character.Gender, character.Appearance, character.Style, character.Prompt, character.ImageURL, character.RefImageURL, string(actions), string(expressions), character.UseCount, character.Version, character.CreatedAt, character.UpdatedAt}
	if available {
		var rowBody []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(c) FROM library_characters c WHERE id=$1`, character.ID).Scan(&rowBody); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		} else if err == nil {
			var row map[string]any
			if err := json.Unmarshal(rowBody, &row); err != nil {
				return err
			}
			if err := validateSourceTimestampFields("library_characters", row, map[string]any{"created_at": character.CreatedAt}); err != nil {
				return err
			}
		}
		metadata, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": character.CreatedAt, "updated_at": character.UpdatedAt}))
		if err != nil {
			return err
		}
		args = append(args, string(metadata))
		columns, placeholders = ",source_timestamps", ",$19::jsonb"
		update = `,source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(library_characters.source_timestamps->'values','{}'::jsonb)||(EXCLUDED.source_timestamps->'values'))`
	}
	command, err := tx.Exec(ctx, `INSERT INTO library_characters(id,owner_id,name,category,role,age,gender,appearance,style,prompt,image_url,ref_image_url,actions,expressions,use_count,version,created_at,updated_at`+columns+`)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15,$16,$17,$18`+placeholders+`)
		ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,category=EXCLUDED.category,role=EXCLUDED.role,age=EXCLUDED.age,gender=EXCLUDED.gender,appearance=EXCLUDED.appearance,style=EXCLUDED.style,prompt=EXCLUDED.prompt,image_url=EXCLUDED.image_url,ref_image_url=EXCLUDED.ref_image_url,actions=EXCLUDED.actions,expressions=EXCLUDED.expressions,use_count=EXCLUDED.use_count,version=EXCLUDED.version,updated_at=EXCLUDED.updated_at`+update+` WHERE library_characters.owner_id=EXCLUDED.owner_id`, args...)
	if err != nil {
		return fmt.Errorf("save library character: %w", err)
	}
	if command.RowsAffected() != 1 {
		return errors.New("library character belongs to another owner")
	}
	return nil
}

func syncLibraryVersions(ctx context.Context, tx pgx.Tx, character *content.LibraryCharacter, versions []*content.CharacterVersion) error {
	available, err := libraryCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, version := range versions {
		if version == nil || version.ID == "" || version.CharacterID != character.ID || version.Snapshot.ID != character.ID || version.Snapshot.OwnerID != character.OwnerID || version.Version < 1 || version.Snapshot.Version != version.Version || seen[version.ID] {
			return errors.New("library history has invalid ownership or version")
		}
		seen[version.ID] = true
		body, err := json.Marshal(version.Snapshot)
		if err != nil {
			return err
		}
		matches, err := existingProjectionRow(ctx, tx, "library_character_versions", version.ID, map[string]any{"character_id": character.ID, "version": version.Version, "schema_version": 1, "label": version.Label, "snapshot": version.Snapshot, "created_at": version.CreatedAt})
		if err != nil {
			return err
		}
		if matches {
			continue
		}
		columns, placeholders := "", ""
		args := []any{version.ID, character.ID, version.Version, version.Label, string(body), version.CreatedAt}
		if available {
			metadata, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": version.CreatedAt}))
			if err != nil {
				return err
			}
			args = append(args, string(metadata))
			columns, placeholders = ",source_timestamps", ",$7::jsonb"
		}
		if _, err := tx.Exec(ctx, "INSERT INTO library_character_versions(id,character_id,version,label,snapshot,created_at"+columns+") VALUES($1,$2,$3,$4,$5::jsonb,$6"+placeholders+")", args...); err != nil {
			return err
		}
	}
	return nil
}
