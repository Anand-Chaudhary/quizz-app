CREATE TABLE quizzes(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL,
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 3 AND 120),
    description TEXT NOT NULL DEFAULT '',
    is_published BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_quizzes_owner_created ON quizzes(owner_id, created_at DESC);

CREATE TABLE quiz_questions(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    quiz_id UUID NOT NULL REFERENCES quizzes(id) ON DELETE CASCADE,
    prompt TEXT NOT NULL CHECK (char_length(prompt) BETWEEN 3 AND 500),
    options JSONB NOT NULL,
    correct_index SMALLINT NOT NULL CHECK (correct_index BETWEEN 0 AND 3),
    time_limit_sec SMALLINT NOT NULL DEFAULT 20 CHECK (time_limit_sec BETWEEN 5 AND 120),
    points INTEGER NOT NULL DEFAULT 1000 CHECK (points BETWEEN 1 AND 10000),
    position INTEGER NOT NULL CHECK (position >= 0),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE (quiz_id, position),
    CHECK (jsonb_typeof(options) = 'array' AND jsonb_array_length(options) = 4)
);

CREATE INDEX idx_quiz_questions_quiz_position ON quiz_questions(quiz_id, position);