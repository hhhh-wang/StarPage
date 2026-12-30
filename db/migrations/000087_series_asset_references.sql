-- +goose Up
-- 换封面需要移除本系列原有的保护记录，即使原素材的公开来源已经撤回。
-- +goose StatementBegin
CREATE FUNCTION starpage_series_reference_target(kind_key text, series_key text)
RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT kind_key='series' AND current_setting('app.repository_projection',true)='1'
    AND series_key=current_setting('app.series_command_id',true)
    AND EXISTS (SELECT 1 FROM series s WHERE s.id=series_key AND s.deleted_at IS NULL
                AND s.owner_id=current_setting('app.user_id',true));
$$;
-- +goose StatementEnd

CREATE POLICY asset_references_series_select ON asset_references FOR SELECT
  USING (starpage_series_reference_target(resource_type,resource_id));
CREATE POLICY asset_references_series_delete ON asset_references FOR DELETE
  USING (starpage_series_reference_target(resource_type,resource_id));

-- 系列作者仅能为当前封面插入保护记录。公开时还须独立核对素材作者或公共目录的有效来源。
CREATE POLICY asset_references_series_insert ON asset_references FOR INSERT WITH CHECK (
  starpage_series_reference_target(resource_type,resource_id)
  AND EXISTS (
    SELECT 1 FROM series s
    JOIN media_access_references r ON r.source_type='series' AND r.source_id=s.id
    WHERE s.id=asset_references.resource_id AND s.cover_url<>''
      AND r.resource_kind='asset' AND r.resource_id=asset_references.asset_id
      AND r.scope='user' AND r.subject_id=s.owner_id AND r.owner_id=s.owner_id
      AND (s.status<>'published' OR starpage_media_public_source('asset',asset_references.asset_id))
  )
);

-- +goose Down
DROP POLICY asset_references_series_insert ON asset_references;
DROP POLICY asset_references_series_delete ON asset_references;
DROP POLICY asset_references_series_select ON asset_references;
DROP FUNCTION starpage_series_reference_target(text,text);
