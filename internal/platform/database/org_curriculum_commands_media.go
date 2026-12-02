package database

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var orgCommandMediaPath = regexp.MustCompile(`/api/(?:public/)?v1/(assets|artworks)/([A-Za-z0-9_-]+)`)

// 机构媒体沿真实机构权限登记，不把没有UserID的机构管理者伪造成作者。
func syncOrgCommandMedia(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, sourceType, sourceID string, value any, permission string, userIDs []string) error {
	if principal == nil || principal.Actor.OrganizationID == "" || sourceID == "" || !identity.HasOrgPermission(principal.Principal.Role, permission) {
		return errors.New("institution command media scope is invalid")
	}
	switch sourceType {
	case "courses", "orgTemplates", "orgExhibitions":
	case "org_operation_results":
		if !strings.HasPrefix(sourceID, principal.Actor.OrganizationID+":"+orgCommandSubject(principal.Actor)+":") {
			return errors.New("institution original media subject is invalid")
		}
	default:
		return errors.New("institution command media source is invalid")
	}
	if sourceType != "courses" && len(userIDs) != 0 {
		return errors.New("institution command media member grants are invalid")
	}
	var references []documentMediaReference
	if value != nil {
		var err error
		references, err = prepareOrgCommandMedia(ctx, tx, principal, sourceType, sourceID, value)
		if err != nil {
			return err
		}
	}
	subjects := make([]string, 0, len(userIDs))
	seen := map[string]bool{}
	for _, userID := range userIDs {
		if userID == "" || seen[userID] {
			continue
		}
		var active bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN org_members m ON m.user_id=u.id AND m.organization_id=$1
		 WHERE u.id=$2 AND u.organization_id=$1 AND u.status='active' AND u.deleted_at IS NULL
		 AND m.status='active' AND m.role=u.role AND m.role IN ('student','teacher'))`, principal.Actor.OrganizationID, userID).Scan(&active); err != nil {
			return err
		}
		if !active {
			return apperr.Conflict("课程关联成员已变化，请重新读取后核对")
		}
		seen[userID] = true
		subjects = append(subjects, userID)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM asset_references WHERE resource_type=$1 AND resource_id=$2`, sourceType, sourceID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_access_references WHERE source_type=$1 AND source_id=$2`, sourceType, sourceID); err != nil {
		return err
	}
	for _, reference := range references {
		if reference.Kind == media.ResourceAsset && reference.Protective {
			if _, err := tx.Exec(ctx, `INSERT INTO asset_references(asset_id,resource_type,resource_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, reference.Asset.ID, sourceType, sourceID); err != nil {
				return err
			}
		}
		if !reference.Access {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id)
		 VALUES($1,$2,'organization','',$3,'',$4,$5,$6) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, principal.Actor.OrganizationID, permission, sourceType, sourceID); err != nil {
			return err
		}
		if sourceType != "org_operation_results" {
			if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id)
			 VALUES($1,$2,'admin','','','',$3,$4,$5) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, permission, sourceType, sourceID); err != nil {
				return err
			}
		}
		for _, userID := range subjects {
			if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id)
			 VALUES($1,$2,'user',$3,$4,'','',$5,$6) ON CONFLICT DO NOTHING`, reference.Kind, reference.Asset.ID, userID, principal.Actor.OrganizationID, sourceType, sourceID); err != nil {
				return err
			}
		}
	}
	return nil
}

func syncOrgCourseMediaUsersForMember(ctx context.Context, tx pgx.Tx, organizationID, userID string) error {
	if organizationID == "" || userID == "" {
		return errors.New("institution course media member scope is invalid")
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT cc.course_id
 FROM users u
 JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id
 JOIN classes c ON c.organization_id=m.organization_id
 JOIN class_courses cc ON cc.class_id=c.id
 WHERE u.id=$2 AND u.organization_id=$1 AND u.status='active' AND u.deleted_at IS NULL
   AND m.status='active' AND m.role=u.role AND m.role IN ('teacher','student')
   AND (c.teacher_id=u.id OR EXISTS(
     SELECT 1 FROM org_member_classes mc
     WHERE mc.member_id=m.id AND mc.organization_id=m.organization_id AND mc.class_id=c.id
   ))
 ORDER BY cc.course_id`, organizationID, userID)
	if err != nil {
		return err
	}
	courseIDs := []string{}
	for rows.Next() {
		var courseID string
		if err := rows.Scan(&courseID); err != nil {
			rows.Close()
			return err
		}
		courseIDs = append(courseIDs, courseID)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, courseID := range courseIDs {
		var lockedCourseID string
		if err := tx.QueryRow(ctx, `SELECT id FROM courses
		 WHERE id=$1 AND (organization_id=$2 OR organization_id IS NULL) FOR UPDATE`, courseID, organizationID).Scan(&lockedCourseID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errors.New("institution course media membership target is unavailable")
			}
			return err
		}
		var current bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(
		 SELECT 1 FROM users u
		 JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id
		 JOIN classes c ON c.organization_id=m.organization_id
		 JOIN class_courses cc ON cc.class_id=c.id
		 WHERE u.id=$2 AND u.organization_id=$1 AND u.status='active' AND u.deleted_at IS NULL
		   AND m.status='active' AND m.role=u.role AND m.role IN ('teacher','student')
		   AND cc.course_id=$3
		   AND (c.teacher_id=u.id OR EXISTS(
		     SELECT 1 FROM org_member_classes mc
		     WHERE mc.member_id=m.id AND mc.organization_id=m.organization_id AND mc.class_id=c.id
		   )))`, organizationID, userID, lockedCourseID).Scan(&current); err != nil {
			return err
		}
		if !current {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id)
		 SELECT r.resource_kind,r.resource_id,'user',$1,$2,'','',r.source_type,r.source_id
		 FROM media_access_references r
		 WHERE r.source_type='courses' AND r.source_id=$3 AND r.scope='organization' AND r.organization_id=$2
		 ON CONFLICT DO NOTHING`, userID, organizationID, lockedCourseID); err != nil {
			return err
		}
	}
	return nil
}

func prepareOrgCommandMedia(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, sourceType, sourceID string, value any) ([]documentMediaReference, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var structured any
	if err := json.Unmarshal(body, &structured); err != nil {
		return nil, err
	}
	var target struct {
		ID             string `json:"id"`
		OrganizationID string `json:"organizationId"`
		SchoolID       string `json:"schoolId"`
	}
	if err := json.Unmarshal(body, &target); err != nil || firstValue(target.OrganizationID, target.SchoolID) != principal.Actor.OrganizationID || sourceType != "org_operation_results" && target.ID != sourceID {
		return nil, errors.New("institution command media ownership is invalid")
	}
	members, err := loadSchoolSubjects(ctx, tx, principal.Actor, principal.Member)
	if err != nil {
		return nil, err
	}
	teacher := "0"
	if principal.Member != nil {
		teacher = "1"
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.media_principal','organization',true),set_config('app.media_permissions',$1,true),set_config('app.media_teacher',$2,true),set_config('app.media_members',$3,true)`, strings.Join(identity.OrgPermissions(principal.Principal.Role), ","), teacher, strings.Join(members, ",")); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT kind,metadata||jsonb_build_object('id',id,'ownerId',owner_id,'organizationId',organization_id,'status',status)
	 FROM media_access_resources WHERE kind IN ('asset','artwork') ORDER BY kind,id`)
	if err != nil {
		return nil, err
	}
	resources := []documentMediaReference{}
	for rows.Next() {
		var item documentMediaReference
		var metadata []byte
		if err := rows.Scan(&item.Kind, &metadata); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal(metadata, &item.Asset); err != nil {
			rows.Close()
			return nil, err
		}
		resources = append(resources, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	mediaValues := media.HistoricalMediaValues(structured)
	result := []documentMediaReference{}
	known := map[string]bool{}
	for _, item := range resources {
		asset := item.Asset
		protective, access := media.ReferencesAsset(structured, asset), media.ReferencesAsset(mediaValues, asset)
		if !protective && !access {
			continue
		}
		if item.Kind == media.ResourceAsset {
			if err := tx.QueryRow(ctx, `SELECT owner_id,COALESCE(organization_id,''),CASE WHEN deleted_at IS NOT NULL THEN 'deleted' ELSE status END FROM assets WHERE id=$1 FOR SHARE`, asset.ID).Scan(&asset.OwnerID, &asset.OrganizationID, &asset.Status); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.Forbidden("内容包含当前机构无权使用的素材")
			} else if err != nil {
				return nil, err
			}
		} else {
			if err := tx.QueryRow(ctx, `SELECT owner_id,organization_id,status FROM media_access_resources WHERE kind=$1 AND id=$2 FOR SHARE`, item.Kind, asset.ID).Scan(&asset.OwnerID, &asset.OrganizationID, &asset.Status); err != nil {
				return nil, err
			}
		}
		if asset.Status == "rejected" || asset.Status == "deleted" {
			return nil, apperr.Conflict("内容包含已拒绝或删除的素材，请重新选择素材")
		}
		var fileStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM generated_file_intents WHERE kind=$1 AND resource_id=$2 AND status IN ('deleting','deleted') FOR SHARE`, item.Kind, asset.ID).Scan(&fileStatus); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if fileStatus == "deleting" || fileStatus == "deleted" {
			return nil, apperr.Conflict("内容包含已清理的文件，请重新选择素材")
		}
		if access && asset.OrganizationID != principal.Actor.OrganizationID {
			var allowed bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM media_access_references r WHERE r.resource_kind=$1 AND r.resource_id=$2 AND starpage_media_reference_visible(r)
			 AND (r.scope='public' AND $3='ready' OR $1='artwork' AND $4='' AND r.scope='organization' AND r.organization_id=$5 AND r.source_type='courses'))`, item.Kind, asset.ID, asset.Status, asset.OrganizationID, principal.Actor.OrganizationID).Scan(&allowed); err != nil {
				return nil, err
			}
			if !allowed {
				return nil, apperr.Forbidden("内容包含当前机构无权使用的私有媒体")
			}
		}
		result = append(result, documentMediaReference{Kind: item.Kind, Asset: asset, Protective: protective, Access: access})
		if access {
			known[item.Kind+":"+asset.ID] = true
		}
	}
	for _, text := range mediaValues {
		if text, ok := text.(string); ok {
			for _, match := range orgCommandMediaPath.FindAllStringSubmatch(text, -1) {
				kind := media.ResourceAsset
				if match[1] == "artworks" {
					kind = media.ResourceArtwork
				}
				if !known[kind+":"+match[2]] {
					return nil, apperr.Forbidden("内容包含当前机构无法核对的站内媒体")
				}
			}
		}
	}
	return result, nil
}
