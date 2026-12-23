CREATE TABLE activity_log (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id bigint REFERENCES instances ON DELETE CASCADE,
 instance_name text NOT NULL,
 level text NOT NULL CHECK(level IN ('debug','info','warn','error')),
 skill text,
 message text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX activity_page ON activity_log(created_at DESC,id DESC);
CREATE INDEX instance_activity ON activity_log(instance_id);
