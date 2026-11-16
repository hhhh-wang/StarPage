-- +goose Up
ALTER TABLE generation_jobs ADD COLUMN creative_source_stamp text NOT NULL DEFAULT '' CHECK (creative_source_stamp='' OR creative_source_stamp ~ '^[0-9a-f]{64}$');
-- +goose StatementBegin
CREATE FUNCTION starpage_creative_generation_source_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.creative_source_stamp IS DISTINCT FROM NEW.creative_source_stamp THEN
    IF OLD.creative_source_stamp<>'' OR current_setting('app.repository_projection',true) IS DISTINCT FROM '1'
      OR current_setting('app.creative_generation_source_backfill',true) IS DISTINCT FROM '1' THEN
      RAISE EXCEPTION 'original creative generation source is immutable';
    END IF;
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER creative_generation_source_immutable BEFORE UPDATE ON generation_jobs FOR EACH ROW EXECUTE FUNCTION starpage_creative_generation_source_immutable();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
  IF EXISTS(SELECT 1 FROM generation_jobs WHERE creative_source_stamp<>'')
    OR EXISTS(SELECT 1 FROM application_state a CROSS JOIN LATERAL jsonb_each(COALESCE(a.payload->'jobsById','{}'::jsonb)) j WHERE COALESCE(j.value->>'creativeSourceStamp','')<>'') THEN
    RAISE EXCEPTION 'creative generation downgrade would discard original source evidence';
  END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER creative_generation_source_immutable ON generation_jobs;
DROP FUNCTION starpage_creative_generation_source_immutable();
ALTER TABLE generation_jobs DROP COLUMN creative_source_stamp;
