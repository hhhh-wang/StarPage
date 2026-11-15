package database

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func readContentCommandLibraryMap(ctx context.Context, tx pgx.Tx, ownerID string) (map[string]content.LibraryCharacter, error) {
	values, err := queryDomainRows[content.LibraryCharacter](ctx, tx, `SELECT jsonb_build_object('id',id,'ownerId',owner_id,'name',name,'category',category,'role',role,'age',age,'gender',gender,'appearance',appearance,'style',style,'prompt',prompt,'imageUrl',image_url,'refImageUrl',ref_image_url,'actions',actions,'expressions',expressions,'useCount',use_count,'version',version,'createdAt',created_at,'updatedAt',updated_at) FROM library_characters WHERE owner_id=$1`, nil, ownerID)
	if err != nil {
		return nil, err
	}
	result := map[string]content.LibraryCharacter{}
	for _, value := range values {
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT payload #> $2::text[] FROM application_state WHERE id=$1`, applicationStateID, []string{"characters", value.ID}).Scan(&body); err != nil {
			return nil, err
		}
		var original content.LibraryCharacter
		if len(body) > 0 && string(body) != "null" {
			if err := json.Unmarshal(body, &original); err != nil {
				return nil, err
			}
			if original.ID == value.ID && original.OwnerID == value.OwnerID {
				if original.CreatedAt.Truncate(time.Microsecond).Equal(value.CreatedAt) {
					value.CreatedAt = original.CreatedAt.UTC()
				}
				if original.UpdatedAt.Truncate(time.Microsecond).Equal(value.UpdatedAt) {
					value.UpdatedAt = original.UpdatedAt.UTC()
				}
			}
		}
		result[value.ID] = value
	}
	return result, nil
}

func validateContentBookReferences(ctx context.Context, tx pgx.Tx, ownerID string, book content.Book, document editor.Document, patch content.BookPatch) error {
	characterIDs, shotIDs := []string{}, []string{}
	characters := []content.Character{}
	if patch.Characters != nil {
		characters = book.Characters
	}
	for _, character := range characters {
		characterIDs = append(characterIDs, character.ID)
		if character.SourceLibraryID != "" {
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM library_characters WHERE id=$1 AND owner_id=$2 FOR SHARE`, character.SourceLibraryID, ownerID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return apperr.BadRequest("角色来源不属于当前账号")
			} else if err != nil {
				return err
			}
		}
	}
	var foreign bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM book_characters WHERE id=ANY($1::text[]) AND work_id<>$2)`, characterIDs, book.WorkID).Scan(&foreign); err != nil {
		return err
	}
	if foreign {
		return apperr.BadRequest("角色标识已用于另一部作品")
	}
	pages := map[string]bool{}
	for _, page := range document.Pages {
		pages[page.ID] = true
	}
	shots := []content.Shot{}
	if patch.Shots != nil {
		shots = book.Shots
	}
	for _, shot := range shots {
		shotIDs = append(shotIDs, shot.ID)
		if shot.PageID != "" && !pages[shot.PageID] {
			return apperr.BadRequest("分镜关联的页面不属于当前星页")
		}
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM book_shots WHERE id=ANY($1::text[]) AND work_id<>$2)`, shotIDs, book.WorkID).Scan(&foreign); err != nil {
		return err
	}
	if foreign {
		return apperr.BadRequest("分镜标识已用于另一部作品")
	}
	return nil
}

func applyContentBookCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	user, work, err := readContentCommandWork(ctx, tx, actor, input.WorkID, false, true)
	if err != nil {
		return nil, nil, err
	}
	book, err := readContentCommandBook(ctx, tx, work.ID, true)
	if err != nil {
		return nil, nil, err
	}
	if err := checkContentCommandVersion(contentCommandExpected(input), book.UpdatedAt, "创作设定"); err != nil {
		return nil, nil, err
	}
	if err := checkContentCommandVersion(runtime.WorkUpdatedAt, work.UpdatedAt, "作品封面来源"); err != nil {
		return nil, nil, err
	}
	if err := checkContentCommandVersion(runtime.BookUpdatedAt, book.UpdatedAt, "角色设定来源"); err != nil {
		return nil, nil, err
	}
	patches := []compatibilityPatch{}
	var character *content.Character
	if input.Operation == "patch_book" {
		prepared, err := content.PrepareBookPatch(*book, *input.BookPatch, now, idgen.New)
		if err != nil {
			return nil, nil, apperr.BadRequest(err.Error())
		}
		var document editor.Document
		if input.BookPatch.Shots != nil {
			var err error
			document, err = readCommittedEditorDocument(ctx, tx, work.ID, true)
			var missing *apperr.Error
			if err != nil && (!errors.As(err, &missing) || missing.Status != 404) {
				return nil, nil, err
			}
		}
		if err := validateContentBookReferences(ctx, tx, user.ID, prepared, document, *input.BookPatch); err != nil {
			return nil, nil, err
		}
		*book = prepared
		if input.BookPatch.AgeRange != nil {
			work.AgeRange = book.AgeRange
		}
		if input.BookPatch.Language != nil {
			work.Language = book.Language
		}
	} else if input.Operation == "add_character" {
		url, registered, err := registerContentCommandArtwork(ctx, tx, user, runtime)
		if err != nil {
			return nil, nil, err
		}
		patches = append(patches, registered...)
		created := content.PrepareCreatedCharacter(*input.CharacterInput, *work, idgen.New("chr"), url, now)
		book.Characters = append(book.Characters, created)
		character = &created
		library := content.LibraryCharacter{ID: created.ID, OwnerID: user.ID, Name: created.Name, Category: created.Category, Role: created.Role, Age: created.Age, Gender: created.Gender, Appearance: created.Appearance, Style: created.Style, Prompt: created.Prompt, ImageURL: created.ImageURL, RefImageURL: created.RefImageURL, Actions: created.Actions, Expressions: created.Expressions, CreatedAt: now}
		if err := syncLibraryCharacter(ctx, tx, &library, false); err != nil {
			return nil, nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"characters", library.ID}, Value: library, CreateParent: true})
		if err := syncContentCommandMedia(ctx, tx, user, "characters", library.ID, library); err != nil {
			return nil, nil, err
		}
		book.UpdatedAt = content.NextContentTime(book.UpdatedAt, now)
	} else if input.Operation == "delete_character" {
		found := false
		for index, value := range book.Characters {
			if value.ID == input.CharacterID {
				book.Characters = append(book.Characters[:index], book.Characters[index+1:]...)
				found = true
				break
			}
		}
		if !found {
			return nil, nil, apperr.NotFound("角色不存在")
		}
		book.UpdatedAt = content.NextContentTime(book.UpdatedAt, now)
	} else if input.Operation == "use_library_character" {
		library, err := readContentCommandLibraryMap(ctx, tx, user.ID)
		if err != nil {
			return nil, nil, err
		}
		source, exists := library[input.CharacterID]
		if !exists {
			return nil, nil, apperr.NotFound("角色不存在")
		}
		for _, value := range book.Characters {
			if value.SourceLibraryID == source.ID || value.ID == source.ID {
				return &content.CommandResult{WorkID: work.ID, Book: book, CharacterID: value.ID, Character: &content.CreatedCharacter{Character: value, BookUpdatedAt: book.UpdatedAt}, UpdatedAt: book.UpdatedAt}, nil, nil
			}
		}
		created := content.ReuseLibraryCharacter(source, idgen.New("chr"), now)
		book.Characters = append(book.Characters, created)
		book.UpdatedAt = content.NextContentTime(book.UpdatedAt, now)
		character = &created
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(DISTINCT b.work_id) FROM book_characters b JOIN works w ON w.id=b.work_id WHERE w.owner_id=$1 AND (b.source_library_id=$2 OR b.id=$2)`, user.ID, source.ID).Scan(&count); err != nil {
			return nil, nil, err
		}
		source.UseCount = count + 1
		if _, err := tx.Exec(ctx, `UPDATE library_characters SET use_count=$2 WHERE id=$1 AND owner_id=$3`, source.ID, source.UseCount, user.ID); err != nil {
			return nil, nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"characters", source.ID}, Value: source, CreateParent: true})
	}
	work.UpdatedAt = content.NextContentTime(work.UpdatedAt, book.UpdatedAt)
	if err := writeContentCommandBook(ctx, tx, *book); err != nil {
		return nil, nil, err
	}
	if err := writeContentCommandWork(ctx, tx, *work); err != nil {
		return nil, nil, err
	}
	if err := syncContentCommandMedia(ctx, tx, user, "books", book.WorkID, book); err != nil {
		return nil, nil, err
	}
	patches = append(patches, compatibilityPatch{Path: []string{"works", work.ID}, Value: *work, CreateParent: true}, compatibilityPatch{Path: []string{"books", work.ID}, Value: *book, CreateParent: true})
	result := &content.CommandResult{WorkID: work.ID, Work: work, Book: book, Changed: true, UpdatedAt: book.UpdatedAt}
	if character != nil {
		result.CharacterID, result.Character = character.ID, &content.CreatedCharacter{Character: *character, BookUpdatedAt: book.UpdatedAt}
	}
	return result, patches, nil
}
