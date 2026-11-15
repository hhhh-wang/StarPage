-- +goose Up
DROP INDEX generation_jobs_retry_request_key_uidx;
CREATE UNIQUE INDEX generation_jobs_retry_request_key_uidx ON generation_jobs(retry_admin_id,retry_request_key) WHERE retry_request_key<>'';
-- +goose StatementBegin
CREATE FUNCTION starpage_school_subject_visible(subject text) RETURNS boolean LANGUAGE sql STABLE AS $$
SELECT COALESCE(current_setting('app.school_read',true)='1' AND current_setting('app.organization_id',true)<>'' AND subject IN
  (SELECT jsonb_array_elements_text(COALESCE(NULLIF(current_setting('app.school_subjects',true),''),'[]')::jsonb)),false);
$$;
-- +goose StatementEnd
CREATE POLICY jobs_platform_read ON generation_jobs FOR SELECT USING (current_setting('app.platform_read_scope',true)='jobs');
CREATE POLICY users_school_read ON users FOR SELECT USING (organization_id=starpage_current_organization() AND starpage_school_subject_visible(id));
CREATE POLICY works_school_read ON works FOR SELECT USING (starpage_school_subject_visible(owner_id));
CREATE POLICY accounts_school_read ON point_accounts FOR SELECT USING (starpage_school_subject_visible(user_id));
CREATE POLICY books_school_read ON books FOR SELECT USING (current_setting('app.school_preview',true)='1' AND EXISTS(SELECT 1 FROM works w WHERE w.id=books.work_id AND starpage_school_subject_visible(w.owner_id)));
CREATE POLICY characters_school_read ON book_characters FOR SELECT USING (current_setting('app.school_preview',true)='1' AND EXISTS(SELECT 1 FROM works w WHERE w.id=book_characters.work_id AND starpage_school_subject_visible(w.owner_id)));
CREATE POLICY book_shots_school_read ON book_shots FOR SELECT USING (current_setting('app.school_preview',true)='1' AND EXISTS(SELECT 1 FROM works w WHERE w.id=book_shots.work_id AND starpage_school_subject_visible(w.owner_id)));
CREATE POLICY documents_school_read ON editor_documents FOR SELECT USING (current_setting('app.school_preview',true)='1' AND EXISTS(SELECT 1 FROM works w WHERE w.id=editor_documents.work_id AND starpage_school_subject_visible(w.owner_id)));
CREATE POLICY videos_school_read ON video_projects FOR SELECT USING (current_setting('app.school_preview',true)='1' AND starpage_school_subject_visible(owner_id));
CREATE POLICY shots_school_read ON video_shots FOR SELECT USING (current_setting('app.school_preview',true)='1' AND EXISTS(SELECT 1 FROM works w WHERE w.id=video_shots.work_id AND starpage_school_subject_visible(w.owner_id)));
CREATE POLICY sets_school_read ON card_sets FOR SELECT USING (current_setting('app.school_preview',true)='1' AND starpage_school_subject_visible(owner_id));
CREATE POLICY cards_school_read ON cards FOR SELECT USING (current_setting('app.school_preview',true)='1' AND starpage_school_subject_visible(owner_id));
CREATE POLICY themes_school_read ON card_themes FOR SELECT USING (current_setting('app.school_preview',true)='1' AND EXISTS(SELECT 1 FROM card_sets s WHERE s.theme_id=card_themes.id AND starpage_school_subject_visible(s.owner_id)));

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM generation_jobs WHERE retry_request_key<>'' GROUP BY retry_request_key HAVING count(*)>1) THEN
    RAISE EXCEPTION 'school jobs downgrade would merge different operator retry requests';
  END IF;
END $$;
-- +goose StatementEnd
DROP INDEX generation_jobs_retry_request_key_uidx;
CREATE UNIQUE INDEX generation_jobs_retry_request_key_uidx ON generation_jobs(retry_request_key) WHERE retry_request_key<>'';
DROP POLICY jobs_platform_read ON generation_jobs;
DROP POLICY users_school_read ON users;
DROP POLICY works_school_read ON works;
DROP POLICY accounts_school_read ON point_accounts;
DROP POLICY books_school_read ON books;
DROP POLICY characters_school_read ON book_characters;
DROP POLICY book_shots_school_read ON book_shots;
DROP POLICY documents_school_read ON editor_documents;
DROP POLICY videos_school_read ON video_projects;
DROP POLICY shots_school_read ON video_shots;
DROP POLICY sets_school_read ON card_sets;
DROP POLICY cards_school_read ON cards;
DROP POLICY themes_school_read ON card_themes;
DROP FUNCTION starpage_school_subject_visible(text);
