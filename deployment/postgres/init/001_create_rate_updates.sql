CREATE TABLE IF NOT EXISTS rate_updates (
    id UUID PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('pending', 'completed', 'failed')),
    rate DOUBLE PRECISION,
    target_currency VARCHAR(4) NOT NULL,
    base_currency VARCHAR(4) NOT NULL,
    updated_at TIMESTAMPTZ,
    CHECK (status <> 'completed' OR (rate IS NOT NULL AND updated_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS rate_updates_latest_completed_idx
    ON rate_updates (base_currency, target_currency, updated_at DESC)
    WHERE status = 'completed';