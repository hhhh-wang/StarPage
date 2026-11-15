-- +goose Up
ALTER TABLE application_state ADD COLUMN timestamp_projection_version integer NOT NULL DEFAULT 0 CHECK (timestamp_projection_version IN (0,1));
-- +goose StatementBegin
DO $$ DECLARE target text; BEGIN
  FOREACH target IN ARRAY ARRAY['users','admin_users','organizations','articles','activities','activity_signups','activity_submissions','feedback','topics',
    'courses','submissions','org_templates','org_exhibitions','feature_flags','notification_templates','notification_broadcasts'] LOOP
    EXECUTE format('ALTER TABLE %I ADD COLUMN source_timestamps jsonb NOT NULL DEFAULT ''{}''::jsonb',target);
    EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I CHECK (COALESCE(source_timestamps=''{}''::jsonb OR
      (jsonb_typeof(source_timestamps)=''object'' AND source_timestamps->''schemaVersion''=''1''::jsonb AND jsonb_typeof(source_timestamps->''values'')=''object''),false))',target,target||'_source_timestamps_check');
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ DECLARE target text; populated boolean; BEGIN
  IF EXISTS(SELECT 1 FROM application_state WHERE timestamp_projection_version<>0) THEN
    RAISE EXCEPTION 'timestamp downgrade would lose original version precision';
  END IF;
  FOREACH target IN ARRAY ARRAY['users','admin_users','organizations','articles','activities','activity_signups','activity_submissions','feedback','topics',
    'courses','submissions','org_templates','org_exhibitions','feature_flags','notification_templates','notification_broadcasts'] LOOP
    EXECUTE format('SELECT EXISTS(SELECT 1 FROM %I WHERE source_timestamps<>''{}''::jsonb)',target) INTO populated;
    IF populated THEN RAISE EXCEPTION 'timestamp downgrade would lose original version precision'; END IF;
  END LOOP;
  FOREACH target IN ARRAY ARRAY['users','admin_users','organizations','articles','activities','activity_signups','activity_submissions','feedback','topics',
    'courses','submissions','org_templates','org_exhibitions','feature_flags','notification_templates','notification_broadcasts'] LOOP
    EXECUTE format('ALTER TABLE %I DROP COLUMN source_timestamps',target);
  END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE application_state DROP COLUMN timestamp_projection_version;
