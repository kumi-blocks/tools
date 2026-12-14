CREATE TABLE notes (
    id         uuid        PRIMARY KEY,
    tenant_id  uuid        NOT NULL,
    text       text        NOT NULL,
    created_at timestamptz NOT NULL
);

ALTER TABLE notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE notes FORCE ROW LEVEL SECURITY;
CREATE POLICY notes_tenant ON notes
    USING (tenant_id = current_setting('kumi.tenant_id', true)::uuid)
    WITH CHECK (tenant_id = current_setting('kumi.tenant_id', true)::uuid);
