CREATE TABLE game_results (
    id SERIAL PRIMARY KEY,
    game_id INT NOT NULL,
    player_name TEXT NOT NULL CHECK (char_length(player_name) BETWEEN 1 AND 50),
    score INT NOT NULL CHECK(score >= 0),
    rank INT NOT NULL CHECK(rank >= 0),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    submitted_at TIMESTAMP NOT NULL DEFAULT now(),
    UNIQUE (game_id, player_name)
);

CREATE INDEX idx_game_results_game_rank ON game_results(game_id, rank, score DESC);