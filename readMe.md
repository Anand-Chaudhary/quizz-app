# Realtime Quiz Platform

A live, Kahoot-style quiz platform built as a learning project: **Go microservices, React, Docker, AWS, Kubernetes (EKS), Prometheus and Grafana.**

This repository is the companion code for the YouTube series *How Real Software Is Built*. The series takes one project through the whole life of real software: design, code, containers, a first cloud deploy, Kubernetes, and monitoring.

> **Status:** in development. Folders and commands marked *(planned)* are added as the series progresses.

> **Not production software.** Microservices are used here to learn how real systems are built, deployed and monitored. For most new products, starting with a monolith is the better choice.

## What it does

1. A **host** signs in, builds a quiz (multiple-choice questions with a time limit and points) and starts a game.
2. The game gets a **join code**.
3. **Players** join with the code and a nickname. No account is needed.
4. Questions are shown with a countdown, players answer on their own devices, and scores update live.
5. The game ends with a **final leaderboard**.

## Architecture

```
React app (host screen, player screen)
        |  REST + WebSocket
nginx / Ingress  (/api/*, /ws)
        |
+-------+--------+--------------+---------------+
|  Auth  |  Quiz  |     Game     |  Leaderboard  |
+--------+--------+--------------+---------------+
 Postgres  Postgres   Redis          Redis + Postgres
                        \              /
                         RabbitMQ (events)
```

| Service | Responsibility |
|---|---|
| **Auth** | Host registration and login, JWT issuing |
| **Quiz** | Create, read, update and delete quizzes and questions (Postgres) |
| **Game** | Game sessions, join codes, WebSockets, timers, answer validation and scoring. Live state in Redis |
| **Leaderboard** | Consumes scoring events, ranks players in Redis, stores final results in Postgres |

**Events (RabbitMQ):**

| Event | Published by | Consumed by |
|---|---|---|
| `game.started` | Game | Leaderboard |
| `answer.scored` | Game | Leaderboard |
| `game.finished` | Game | Leaderboard |

**Key design decisions:**

- **Game state lives in Redis**, and Redis pub/sub keeps several Game instances in sync, so the Game service can scale horizontally.
- **Each service owns its data.** Auth, Quiz and Leaderboard each have their own database. No service reads another service's tables.
- **No gateway service.** nginx (locally and on EC2) or the Ingress (on EKS) routes traffic, and each service validates the JWT using shared middleware.
- **Known limitation:** the Game instance that starts a game runs its timers. If that instance dies, the game ends.

## Tech stack

Go, PostgreSQL, Redis, RabbitMQ, React with TypeScript, Docker and Docker Compose, AWS (ECR, EC2, RDS, Route 53, EKS), Prometheus and Grafana.

## Folder structure

```
.
├── backend/
│   ├── cmd/
│   │   ├── auth/main.go
│   │   ├── quiz/main.go
│   │   ├── game/main.go
│   │   └── leaderboard/main.go
│   ├── internal/
│   │   ├── platform/
│   │   ├── events/
│   │   ├── auth/
│   │   ├── quiz/
│   │   ├── game/
│   │   └── leaderboard/
│   ├── migrations/
│   │   ├── auth/
│   │   ├── quiz/
│   │   └── leaderboard/
│   ├── proto/
│   └── go.mod
├── frontend/
├── deploy/
│   ├── docker/
│   ├── k8s/
│   ├── aws/
│   └── monitoring/
├── docs/
├── scripts/
├── compose.yaml
├── Makefile
└── README.md
```

| Path | What it contains |
|---|---|
| `backend/` | All Go code, in a single Go module (`go.mod`) |
| `backend/cmd/<service>/` | The entry point (`main.go`) for each service. Each one builds into its own binary |
| `backend/internal/platform/` | Shared infrastructure code only: config, logging, Postgres, Redis and RabbitMQ helpers, HTTP helpers, JWT middleware, metrics, health checks. No business logic |
| `backend/internal/events/` | Shared event schemas, so publishers and consumers stay in agreement |
| `backend/internal/<service>/` | The code for each service: handlers, business logic and data access |
| `backend/migrations/<service>/` | Database migrations, one folder per service. Game has none because it uses Redis only |
| `backend/proto/` | gRPC contracts. *Optional, only if a gRPC call is added between services* |
| `frontend/` | The React app for hosts and players |
| `deploy/docker/` | Dockerfile(s) and the nginx config |
| `deploy/k8s/` | Kubernetes manifests *(planned)* |
| `deploy/aws/` | AWS setup files such as `eksctl` or Terraform config *(planned)* |
| `deploy/monitoring/` | Prometheus and Grafana configuration, dashboards and alert rules *(planned)* |
| `docs/` | Architecture diagram, WebSocket message protocol, and the deployment runbook |
| `scripts/` | Helper scripts, including the teardown script *(planned)* |
| `compose.yaml` | Runs the whole stack locally with Docker Compose |
| `Makefile` | Shortcuts for common tasks, run from the repo root |

### Rules for the code

- **Services never import each other's packages.** They talk through HTTP, WebSockets and events only. Go's `internal` rule does not enforce this inside one module, so it is a convention to follow.
- **`platform` stays thin.** If a helper contains business logic, it belongs in a service.
- **Every service exposes** `/healthz`, `/readyz` and `/metrics`, and reads its config from environment variables.

## The series

15 episodes in 7 parts. Every episode has a matching Git tag (`ep01-start`, `ep02-start`, and so on), so you can check out the code as it was at the start of any episode.

| Part | Topic |
|---|---|
| 1 | Foundations: introduction, architecture, repo and local infrastructure |
| 2 | Backend: Auth and Quiz, Game, Leaderboard with RabbitMQ and tests |
| 3 | Frontend: React host and player apps |
| 4 | Containers: Docker and Docker Compose |
| 5 | AWS with Docker: EC2, ECR, Route 53, HTTPS, RDS |
| 6 | Kubernetes on EKS: concepts, cluster, deployment |
| 7 | Monitoring and wrap-up: Prometheus, Grafana, alerts, load test, teardown |

Playlist: https://youtube.com

To jump to an episode's starting code:

```bash
git checkout ep05-start
```

## Getting started

```
    git clone https://github.com/Anand-Chaudhary/quizz-app.git
    cd quizz-app
    docker compose up
```

You will need Git, a terminal, Go, Node.js and Docker.

## Scope

**In scope:** host login, quiz creation, live games with join codes, timed multiple-choice questions, live scoring, a final leaderboard.

**Out of scope, on purpose:** player accounts, teams, images or media in questions, question banks, analytics, replays, chat, recovery of a game when its host instance dies, service mesh, distributed tracing.

## A note on AWS costs

The AWS and EKS episodes create resources that are billed by the hour, such as EKS clusters, load balancers and NAT gateways. Set up a billing alarm before you start, check current AWS pricing, and tear everything down when you finish. The final episode covers teardown, and `scripts/` will include a teardown script.