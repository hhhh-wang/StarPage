-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_media_reference_visible(ref media_access_references) RETURNS boolean LANGUAGE sql STABLE AS $$
SELECT CASE ref.scope
  WHEN 'public' THEN CASE ref.source_type
    WHEN 'publications' THEN EXISTS(SELECT 1 FROM publications p WHERE p.id=ref.source_id AND p.status='published' AND NOT p.work_deleted)
    WHEN 'series' THEN EXISTS(SELECT 1 FROM series s WHERE s.id=ref.source_id AND s.status='published' AND EXISTS(SELECT 1 FROM publications p WHERE p.series_ref=s.id AND p.author_id=s.owner_id AND p.status='published' AND NOT p.work_deleted))
    WHEN 'articles' THEN EXISTS(SELECT 1 FROM articles a WHERE a.id=ref.source_id AND a.status='published')
    WHEN 'activities' THEN EXISTS(SELECT 1 FROM activities a WHERE a.id=ref.source_id AND a.status='published')
    WHEN 'topics' THEN EXISTS(SELECT 1 FROM topics t WHERE t.id=ref.source_id AND t.enabled)
    WHEN 'banners' THEN EXISTS(SELECT 1 FROM banners b WHERE b.id=ref.source_id AND b.enabled)
    WHEN 'courses' THEN EXISTS(SELECT 1 FROM courses c WHERE c.id=ref.source_id AND c.organization_id IS NULL AND c.status='published')
    WHEN 'cardThemes' THEN EXISTS(SELECT 1 FROM card_themes t WHERE t.id=ref.source_id AND t.enabled)
    ELSE ref.source_type IN ('settings','presets','music','voices','styles','printProducts') END
  WHEN 'user' THEN ref.subject_id=current_setting('app.user_id',true) AND (ref.source_type<>'courses' OR EXISTS(
    SELECT 1
    FROM users u
    JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id
    JOIN classes cl ON cl.organization_id=m.organization_id
    JOIN class_courses cc ON cc.class_id=cl.id
    JOIN courses c ON c.id=cc.course_id
    WHERE u.id=ref.subject_id
      AND u.status='active'
      AND u.deleted_at IS NULL
      AND m.status='active'
      AND u.role=m.role
      AND c.id=ref.source_id
      AND c.status='published'
      AND (c.organization_id IS NULL OR c.organization_id=m.organization_id)
      AND (cl.teacher_id=u.id OR EXISTS(
        SELECT 1 FROM org_member_classes mc
        WHERE mc.member_id=m.id AND mc.organization_id=m.organization_id AND mc.class_id=cl.id
      ))
  ))
  WHEN 'admin' THEN current_setting('app.media_principal',true)='admin' AND (ref.permission=ANY(string_to_array(current_setting('app.media_permissions',true),',')) OR '*'=ANY(string_to_array(current_setting('app.media_permissions',true),',')))
  WHEN 'organization' THEN ref.organization_id=current_setting('app.organization_id',true) AND current_setting('app.media_principal',true)='organization' AND ref.permission=ANY(string_to_array(current_setting('app.media_permissions',true),',')) AND (ref.owner_id<>'' AND ref.owner_id=ANY(string_to_array(current_setting('app.media_members',true),',')) OR ref.owner_id='' AND (current_setting('app.media_teacher',true)<>'1' OR ref.source_type='orgExhibitions' OR ref.source_type='orgTemplates' AND EXISTS(SELECT 1 FROM org_templates t WHERE t.id=ref.source_id AND t.organization_id=ref.organization_id AND t.status='published')))
  ELSE false END;
$$;
-- +goose StatementEnd

INSERT INTO media_access_references(resource_kind,resource_id,scope,subject_id,organization_id,owner_id,permission,source_type,source_id)
SELECT DISTINCT r.resource_kind,r.resource_id,'user',u.id,r.organization_id,'','',r.source_type,r.source_id
FROM media_access_references r
JOIN users u ON u.organization_id=r.organization_id AND u.status='active' AND u.deleted_at IS NULL
JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id AND m.status='active' AND m.role=u.role AND m.role IN ('teacher','student')
JOIN classes c ON c.organization_id=m.organization_id
JOIN class_courses cc ON cc.class_id=c.id AND cc.course_id=r.source_id
JOIN courses course ON course.id=cc.course_id AND course.status='published' AND (course.organization_id IS NULL OR course.organization_id=m.organization_id)
WHERE r.source_type='courses' AND r.scope='organization' AND r.organization_id<>''
  AND (c.teacher_id=u.id OR EXISTS(
    SELECT 1 FROM org_member_classes mc
    WHERE mc.member_id=m.id AND mc.organization_id=m.organization_id AND mc.class_id=c.id
  ))
ON CONFLICT DO NOTHING;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION starpage_media_reference_visible(ref media_access_references) RETURNS boolean LANGUAGE sql STABLE AS $$
SELECT CASE ref.scope
  WHEN 'public' THEN CASE ref.source_type
    WHEN 'publications' THEN EXISTS(SELECT 1 FROM publications p WHERE p.id=ref.source_id AND p.status='published' AND NOT p.work_deleted)
    WHEN 'series' THEN EXISTS(SELECT 1 FROM series s WHERE s.id=ref.source_id AND s.status='published' AND EXISTS(SELECT 1 FROM publications p WHERE p.series_ref=s.id AND p.author_id=s.owner_id AND p.status='published' AND NOT p.work_deleted))
    WHEN 'articles' THEN EXISTS(SELECT 1 FROM articles a WHERE a.id=ref.source_id AND a.status='published')
    WHEN 'activities' THEN EXISTS(SELECT 1 FROM activities a WHERE a.id=ref.source_id AND a.status='published')
    WHEN 'topics' THEN EXISTS(SELECT 1 FROM topics t WHERE t.id=ref.source_id AND t.enabled)
    WHEN 'banners' THEN EXISTS(SELECT 1 FROM banners b WHERE b.id=ref.source_id AND b.enabled)
    WHEN 'courses' THEN EXISTS(SELECT 1 FROM courses c WHERE c.id=ref.source_id AND c.organization_id IS NULL AND c.status='published')
    WHEN 'cardThemes' THEN EXISTS(SELECT 1 FROM card_themes t WHERE t.id=ref.source_id AND t.enabled)
    ELSE ref.source_type IN ('settings','presets','music','voices','styles','printProducts') END
  WHEN 'user' THEN ref.subject_id=current_setting('app.user_id',true) AND (ref.source_type<>'courses' OR EXISTS(SELECT 1 FROM users u JOIN org_members m ON m.user_id=u.id AND m.organization_id=u.organization_id JOIN org_member_classes mc ON mc.member_id=m.id AND mc.organization_id=m.organization_id JOIN classes cl ON cl.id=mc.class_id AND cl.organization_id=m.organization_id JOIN class_courses cc ON cc.class_id=cl.id JOIN courses c ON c.id=cc.course_id WHERE u.id=ref.subject_id AND u.status='active' AND m.status='active' AND u.role=m.role AND c.id=ref.source_id AND c.status='published' AND (c.organization_id IS NULL OR c.organization_id=m.organization_id)))
  WHEN 'admin' THEN current_setting('app.media_principal',true)='admin' AND (ref.permission=ANY(string_to_array(current_setting('app.media_permissions',true),',')) OR '*'=ANY(string_to_array(current_setting('app.media_permissions',true),',')))
  WHEN 'organization' THEN ref.organization_id=current_setting('app.organization_id',true) AND current_setting('app.media_principal',true)='organization' AND ref.permission=ANY(string_to_array(current_setting('app.media_permissions',true),',')) AND (ref.owner_id<>'' AND ref.owner_id=ANY(string_to_array(current_setting('app.media_members',true),',')) OR ref.owner_id='' AND (current_setting('app.media_teacher',true)<>'1' OR ref.source_type='orgExhibitions' OR ref.source_type='orgTemplates' AND EXISTS(SELECT 1 FROM org_templates t WHERE t.id=ref.source_id AND t.organization_id=ref.organization_id AND t.status='published')))
  ELSE false END;
$$;
-- +goose StatementEnd
