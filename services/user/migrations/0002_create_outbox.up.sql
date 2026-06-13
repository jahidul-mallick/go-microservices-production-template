-- Transactional outbox: domain events staged in the SAME tx as state changes.
-- A relay polls unpublished rows (FOR UPDATE SKIP LOCKED) and ships them to
-- Kafka, then sets published_at. See pkg docs / event-flow.md.
CREATE TABLE IF NOT EXISTS outbox (
    id             UUID PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id   TEXT NOT NULL,
    event_type     TEXT NOT NULL,
    payload        JSONB NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at   TIMESTAMPTZ
);

-- Partial index keeps the relay's "find unpublished" scan tiny even as the
-- table grows (published rows are excluded from the index).
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx
    ON outbox (created_at)
    WHERE published_at IS NULL;
