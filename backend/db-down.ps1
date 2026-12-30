# Tears down the stack and removes the one-shot migrate containers.
# Stopped migrate containers keep a reference to the old network ID, which
# breaks the next `docker compose --profile tools up -d`.
docker compose --profile tools down --remove-orphans
docker rm -f quizz-app-auth-migrate quizz-app-quizz-migrate quizz-app-leaderboard-migrate quizz-app-game-migrate 2>$null
