-- +goose Up
-- 保存过的草稿、历史版本和待审快照会保留私人读取引用。公开复用必须另有当前有效的来源。
-- +goose StatementBegin
CREATE FUNCTION starpage_media_public_source(kind_key text, resource_key text)
RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT EXISTS (
    SELECT 1 FROM media_access_resources m
    JOIN media_access_references r ON r.resource_kind=m.kind AND r.resource_id=m.id
    WHERE m.kind=kind_key AND m.id=resource_key AND m.status='ready'
      AND r.scope='public' AND starpage_media_reference_visible(r)
      AND (r.source_type NOT IN ('publications','series') OR r.owner_id=m.owner_id)
  );
$$;
-- +goose StatementEnd

-- 只允许为当前作品刚写入的实际快照添加保护引用。其他作者不能因此修改素材或既有保护记录。
CREATE POLICY asset_references_publication_insert ON asset_references FOR INSERT WITH CHECK (
  current_setting('app.repository_projection',true)='1'
  AND resource_type='publications'
  AND EXISTS (
    SELECT 1 FROM publications p
    JOIN works w ON w.id=p.work_id AND w.owner_id=p.author_id
    JOIN media_access_references r ON r.source_id=p.id AND r.source_type='publications'
    WHERE p.id=asset_references.resource_id AND p.work_id=current_setting('app.editor_command_work',true)
      AND p.author_id=current_setting('app.user_id',true) AND w.deleted_at IS NULL AND NOT p.work_deleted
      AND r.resource_kind='asset' AND r.resource_id=asset_references.asset_id
      AND r.scope='user' AND r.subject_id=p.author_id AND r.owner_id=p.author_id
  )
  AND starpage_media_public_source('asset',asset_id)
);

-- +goose Down
DROP POLICY asset_references_publication_insert ON asset_references;
DROP FUNCTION starpage_media_public_source(text,text);
