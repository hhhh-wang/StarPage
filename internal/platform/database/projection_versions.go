package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

type projectionVersions struct {
	Editor             int `json:"editor_projection_version"`
	EditorCommand      int `json:"editor_command_projection_version"`
	PublicationCommand int `json:"publication_command_projection_version"`
	ModerationCommand  int `json:"moderation_command_projection_version"`
	AdminMFA           int `json:"admin_mfa_projection_version"`
	OrgCommand         int `json:"org_command_projection_version"`
	ContentCommand     int `json:"content_command_projection_version"`
	LibraryCommand     int `json:"library_command_projection_version"`
	CreativeCommand    int `json:"creative_command_projection_version"`
	Content            int `json:"content_projection_version"`
	Media              int `json:"media_projection_version"`
	MediaAccess        int `json:"media_access_projection_version"`
	Generation         int `json:"generation_projection_version"`
	AIConfiguration    int `json:"ai_configuration_projection_version"`
	AccountActivity    int `json:"account_activity_projection_version"`
	AccountRead        int `json:"account_read_projection_version"`
	Catalog            int `json:"catalog_projection_version"`
	Identity           int `json:"identity_projection_version"`
	Commerce           int `json:"commerce_projection_version"`
	CMS                int `json:"cms_projection_version"`
	Education          int `json:"education_projection_version"`
	Operations         int `json:"operations_projection_version"`
	Publication        int `json:"publication_projection_version"`
	Creative           int `json:"creative_projection_version"`
	Delivery           int `json:"delivery_projection_version"`
	Statistics         int `json:"statistics_projection_version"`
	Timestamp          int `json:"timestamp_projection_version"`
	Export             int `json:"export_projection_version"`
	File               int `json:"file_projection_version"`
}

func legacyProjectionVersions() projectionVersions {
	return projectionVersions{Identity: -1, Commerce: -1, CMS: -1, Education: -1, Operations: -1, Publication: -1, Creative: -1, Delivery: -1, Statistics: -1, MediaAccess: -1, Timestamp: -1, Export: -1, File: -1, AIConfiguration: -1, AccountActivity: -1, Catalog: -1, AccountRead: -1, EditorCommand: -1, PublicationCommand: -1, ModerationCommand: -1, AdminMFA: -1, OrgCommand: -1, ContentCommand: -1, LibraryCommand: -1, CreativeCommand: -1}
}

func readProjectionVersions(ctx context.Context, source interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, lock bool) (projectionVersions, []byte, bool, error) {
	result := legacyProjectionVersions()
	var metadata, payload []byte
	query := `SELECT to_jsonb(source)-'payload',payload FROM application_state source WHERE id=$1`
	if lock {
		query += ` FOR UPDATE`
	}
	if err := source.QueryRow(ctx, query, applicationStateID).Scan(&metadata, &payload); errors.Is(err, pgx.ErrNoRows) {
		return result, nil, false, nil
	} else if err != nil {
		return result, nil, false, err
	}
	if err := json.Unmarshal(metadata, &result); err != nil {
		return result, nil, true, err
	}
	return result, payload, true, nil
}

func (v projectionVersions) ready() bool {
	if v.Editor != 1 || v.Content != 1 || v.Media != 1 || v.Generation != 1 {
		return false
	}
	for _, value := range []int{v.Identity, v.Commerce, v.CMS, v.Education, v.Operations, v.Publication, v.Creative, v.Delivery, v.Statistics, v.MediaAccess, v.Timestamp, v.Export, v.File, v.AIConfiguration, v.AccountActivity, v.Catalog, v.AccountRead, v.EditorCommand, v.PublicationCommand, v.ModerationCommand, v.AdminMFA, v.OrgCommand, v.ContentCommand, v.LibraryCommand, v.CreativeCommand} {
		if value >= 0 && value != 1 {
			return false
		}
	}
	return true
}
