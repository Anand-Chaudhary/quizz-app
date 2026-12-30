CREATE TABLE games (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    host_id UUID NOT NULL,
    quiz_id TEXT NOT NULL,
    quiz_title TEXT NOT NULL,
    quiz_snapshot JSONB NOT NULL,
    status TEXT NOT NULL DEFAULT 'lobby'
            CHECK(status IN('lobby', 'in_progress', 'finished', 'abandoned'))
    created_at TIMESTAMPTZ WITH TIME ZONE NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX idx_game_host_id ON games (host_id);