package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

const contentLibraryCharacterJSON = `jsonb_build_object('id',c.id,'ownerId',c.owner_id,'name',c.name,'category',c.category,'role',c.role,'age',c.age,'gender',c.gender,'appearance',c.appearance,'style',c.style,'prompt',c.prompt,'imageUrl',c.image_url,'refImageUrl',c.ref_image_url,'actions',c.actions,'expressions',c.expressions,'useCount',(SELECT count(DISTINCT b.work_id) FROM book_characters b JOIN works w ON w.id=b.work_id WHERE w.owner_id=c.owner_id AND (b.source_library_id=c.id OR b.id=c.id)),'version',c.version,'createdAt',c.created_at,'updatedAt',c.updated_at,'source_timestamps',COALESCE(to_jsonb(c)->'source_timestamps','{}'::jsonb))`

const contentLibraryVersionJSON = `jsonb_build_object('id',v.id,'characterId',v.character_id,'version',v.version,'label',v.label,'snapshot',v.snapshot,'createdAt',v.created_at,'source_timestamps',COALESCE(to_jsonb(v)->'source_timestamps','{}'::jsonb))`

func decodeContentLibraryCharacter(body []byte) (content.LibraryCharacter, error) {
	var result content.LibraryCharacter
	if err := decodeIdentityJSON(body, &result); err != nil {
		return result, err
	}
	if result.ID == "" || result.OwnerID == "" {
		return result, errors.New("library character ownership is invalid")
	}
	if result.Version < 1 {
		result.Version = 1
	}
	if result.UpdatedAt.IsZero() {
		result.UpdatedAt = result.CreatedAt
	}
	return result, nil
}

func readContentCommandLibraryCharacter(ctx context.Context, tx pgx.Tx, ownerID, characterID string, lock bool) (*content.LibraryCharacter, error) {
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return nil, err
	}
	query := `SELECT ` + contentLibraryCharacterJSON + ` FROM library_characters c WHERE c.id=$1 AND c.owner_id=$2`
	if lock {
		query += ` FOR UPDATE OF c`
	}
	var body []byte
	if err := tx.QueryRow(ctx, query, characterID, ownerID).Scan(&body); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("角色不存在")
	} else if err != nil {
		return nil, err
	}
	result, err := decodeContentLibraryCharacter(body)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func loadContentLibraryCharacters(ctx context.Context, tx pgx.Tx, ownerID string) ([]content.LibraryCharacter, error) {
	// 旧零时间不能经过历史时区的秒级偏移，JSON时间统一按UTC输出后恢复原精度。
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+contentLibraryCharacterJSON+` FROM library_characters c WHERE c.owner_id=$1 ORDER BY c.created_at DESC,c.id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []content.LibraryCharacter{}
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		character, err := decodeContentLibraryCharacter(body)
		if err != nil {
			return nil, err
		}
		result = append(result, character)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func loadContentLibraryVersions(ctx context.Context, tx pgx.Tx, character *content.LibraryCharacter) ([]*content.CharacterVersion, error) {
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT `+contentLibraryVersionJSON+` FROM library_character_versions v WHERE v.character_id=$1 ORDER BY v.created_at,v.id`, character.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []*content.CharacterVersion{}
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		var version content.CharacterVersion
		if err := decodeIdentityJSON(body, &version); err != nil {
			return nil, err
		}
		if version.ID == "" || version.CharacterID != character.ID || version.Snapshot.ID != character.ID || version.Snapshot.OwnerID != character.OwnerID || version.Version < 1 || version.Snapshot.Version != version.Version {
			return nil, errors.New("saved character history has invalid ownership or version")
		}
		result = append(result, &version)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func checkContentLibraryGeneration(ctx context.Context, tx pgx.Tx, characterID string) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.library_delete_guard',$1,true)`, characterID); err != nil {
		return err
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM generation_jobs WHERE capability='character' AND status IN ('queued','running') AND input#>>'{parameters,characterId}'=$1)`, characterID).Scan(&active); err != nil {
		return err
	}
	if active {
		return apperr.Conflict("角色形象正在生成，请完成后再修改、恢复或删除")
	}
	return nil
}

func checkContentLibraryRemoval(ctx context.Context, tx pgx.Tx, characterID string) error {
	if err := checkContentLibraryGeneration(ctx, tx, characterID); err != nil {
		return err
	}
	var referenced bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM book_characters WHERE source_library_id=$1 OR id=$1)`, characterID).Scan(&referenced); err != nil {
		return err
	}
	if referenced {
		return apperr.Conflict("角色正在被作品引用，暂时不能删除")
	}
	return nil
}

func prepareContentLibraryCommand(ctx context.Context, tx pgx.Tx, user *identity.User, input content.Command, plan *content.CommandPreparation) error {
	if user == nil {
		return apperr.Forbidden("角色库操作需要作者账号")
	}
	if err := requireLibraryCommandProjection(ctx, tx); err != nil {
		return err
	}
	if input.Operation == "create_library_character" {
		plan.Artwork = &content.ArtworkSpec{OwnerID: user.ID, OrganizationID: user.OrganizationID, Prompt: input.LibraryInput.Name + " " + input.LibraryInput.Appearance, Style: contentCommandDefault(input.LibraryInput.Style, "柔光水彩"), Ratio: "1:1"}
		return nil
	}
	character, err := readContentCommandLibraryCharacter(ctx, tx, user.ID, input.CharacterID, false)
	if err != nil {
		return err
	}
	if err := checkContentCommandVersion(input.ExpectedUpdatedAt, character.UpdatedAt, "角色设定"); err != nil {
		return err
	}
	plan.LibraryUpdatedAt = &character.UpdatedAt
	if input.Operation == "delete_library_character" {
		return checkContentLibraryRemoval(ctx, tx, character.ID)
	}
	if input.Operation == "patch_library_character" || input.Operation == "restore_library_character" {
		if err := checkContentLibraryGeneration(ctx, tx, character.ID); err != nil {
			return err
		}
	}
	if input.Operation == "restore_library_character" {
		versions, err := loadContentLibraryVersions(ctx, tx, character)
		if err != nil {
			return err
		}
		for _, version := range versions {
			if version.ID == input.VersionID {
				_, err := content.RestoreLibraryCharacterVersion(*character, *version, character.UpdatedAt)
				return err
			}
		}
		return apperr.NotFound("角色版本不存在")
	}
	return nil
}

func appendContentLibraryVersion(versions []*content.CharacterVersion, character content.LibraryCharacter, label string, now time.Time) []*content.CharacterVersion {
	snapshot := character
	snapshot.Actions, snapshot.Expressions = append([]string{}, character.Actions...), append([]string{}, character.Expressions...)
	return append(versions, &content.CharacterVersion{ID: idgen.New("chv"), CharacterID: character.ID, Version: character.Version, Label: label, Snapshot: snapshot, CreatedAt: now.UTC()})
}

func applyContentLibraryCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, user *identity.User, input content.Command, runtime content.CommandRuntime, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if user == nil || actor.AdminID != "" || actor.UserID != user.ID {
		return nil, nil, apperr.Forbidden("角色库操作需要作者账号")
	}
	if err := requireLibraryCommandProjection(ctx, tx); err != nil {
		return nil, nil, err
	}
	patches := []compatibilityPatch{}
	var character content.LibraryCharacter
	versions := []*content.CharacterVersion{}
	previousVersionCount := 0
	if input.Operation == "create_library_character" {
		url, registered, err := registerContentCommandArtwork(ctx, tx, user, runtime)
		if err != nil {
			return nil, nil, err
		}
		patches = append(patches, registered...)
		character, err = content.PrepareLibraryCharacter(*input.LibraryInput, idgen.New("chr"), user.ID, url, now)
		if err != nil {
			return nil, nil, err
		}
		versions = appendContentLibraryVersion(versions, character, "初始版本", now)
	} else {
		current, err := readContentCommandLibraryCharacter(ctx, tx, user.ID, input.CharacterID, true)
		if err != nil {
			return nil, nil, err
		}
		if err := checkContentCommandVersion(input.ExpectedUpdatedAt, current.UpdatedAt, "角色设定"); err != nil {
			return nil, nil, err
		}
		if err := checkContentCommandVersion(runtime.LibraryUpdatedAt, current.UpdatedAt, "角色来源"); err != nil {
			return nil, nil, err
		}
		if input.Operation == "delete_library_character" {
			return deleteContentLibraryCommand(ctx, tx, user, *current, now)
		}
		if input.Operation == "duplicate_library_character" {
			character = content.DuplicateLibraryCharacter(*current, idgen.New("chr"), now)
			versions = appendContentLibraryVersion(versions, character, "复制自 "+current.Name, now)
		} else {
			if err := checkContentLibraryGeneration(ctx, tx, current.ID); err != nil {
				return nil, nil, err
			}
			versions, err = loadContentLibraryVersions(ctx, tx, current)
			if err != nil {
				return nil, nil, err
			}
			previousVersionCount = len(versions)
			if input.Operation == "patch_library_character" {
				if len(versions) == 0 {
					versions = appendContentLibraryVersion(versions, *current, "编辑前版本", now)
				}
				character, err = content.ApplyCharacterInput(*current, *input.LibraryInput, content.NextContentTime(current.UpdatedAt, now))
				if err != nil {
					return nil, nil, apperr.BadRequest(err.Error())
				}
				versions = appendContentLibraryVersion(versions, character, fmt.Sprintf("编辑版本 %d", character.Version), now)
			} else if input.Operation == "restore_library_character" {
				var target *content.CharacterVersion
				for _, version := range versions {
					if version.ID == input.VersionID {
						target = version
						break
					}
				}
				if target == nil {
					return nil, nil, apperr.NotFound("角色版本不存在")
				}
				character, err = content.RestoreLibraryCharacterVersion(*current, *target, now)
				if err != nil {
					return nil, nil, err
				}
				versions = appendContentLibraryVersion(versions, character, fmt.Sprintf("恢复至版本 %d", target.Version), now)
			} else {
				return nil, nil, apperr.BadRequest("不支持的角色库操作")
			}
		}
	}
	if err := syncLibraryCharacter(ctx, tx, &character, false); err != nil {
		return nil, nil, err
	}
	if err := syncLibraryVersions(ctx, tx, &character, versions); err != nil {
		return nil, nil, err
	}
	if err := syncContentCommandMedia(ctx, tx, user, "characters", character.ID, &character); err != nil {
		return nil, nil, err
	}
	for _, version := range versions[previousVersionCount:] {
		if err := syncContentCommandMedia(ctx, tx, user, "characterVersions", version.ID, version); err != nil {
			return nil, nil, err
		}
	}
	patches = append(patches, compatibilityPatch{Path: []string{"characters", character.ID}, Value: character, CreateParent: true}, compatibilityPatch{Path: []string{"characterVersions", character.ID}, Value: versions, CreateParent: true})
	return &content.CommandResult{CharacterID: character.ID, LibraryCharacter: &character, Changed: true, UpdatedAt: character.UpdatedAt}, patches, nil
}

func deleteContentLibraryCommand(ctx context.Context, tx pgx.Tx, user *identity.User, character content.LibraryCharacter, now time.Time) (*content.CommandResult, []compatibilityPatch, error) {
	if err := checkContentLibraryRemoval(ctx, tx, character.ID); err != nil {
		return nil, nil, err
	}
	versions, err := loadContentLibraryVersions(ctx, tx, &character)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM library_characters WHERE id=$1 AND owner_id=$2`, character.ID, user.ID); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type IN ('characters','library_characters') AND resource_id=$1`, character.ID); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type IN ('characters','library_characters') AND source_id=$1`, character.ID); err != nil {
		return nil, nil, err
	}
	for _, version := range versions {
		if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type IN ('characterVersions','character_history','library_character_versions') AND resource_id=$1`, version.ID); err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type IN ('characterVersions','character_history','library_character_versions') AND source_id=$1`, version.ID); err != nil {
			return nil, nil, err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.content_purge_library',$1,true)`, character.ID); err != nil {
		return nil, nil, err
	}
	rows, err := tx.Query(ctx, `DELETE FROM content_command_receipts WHERE actor_kind='user' AND actor_id=$1 AND owner_id=$1 AND operation IN ('create_library_character','patch_library_character','restore_library_character','duplicate_library_character') AND result->'libraryCharacter'->>'id'=$2 RETURNING actor_kind,actor_id,request_key`, user.ID, character.ID)
	if err != nil {
		return nil, nil, err
	}
	patches := []compatibilityPatch{{Path: []string{"characters", character.ID}, Delete: true}, {Path: []string{"characterVersions", character.ID}, Delete: true}}
	for rows.Next() {
		var kind, actorID, key string
		if err := rows.Scan(&kind, &actorID, &key); err != nil {
			rows.Close()
			return nil, nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"contentCommands", contentCommandKey(kind, actorID, key)}, Delete: true})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	return &content.CommandResult{CharacterID: character.ID, Changed: true, Purged: true, UpdatedAt: now.UTC()}, patches, nil
}
