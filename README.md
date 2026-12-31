# CyberSpace

[![Tests](https://github.com/spryzz3n/BIT-CyberSpace/actions/workflows/tests.yml/badge.svg?branch=imported-code)](https://github.com/spryzz3n/BIT-CyberSpace/actions/workflows/tests.yml)

**Learn • Practice • Secure**

A college platform for cybersecurity learning and supervised, hands-on assessments. Students analyse files and attack isolated lab machines; staff build the levels, start each test and watch it live.

> CyberSpace is for authorized college training only. Attack only the lab machines it gives you.

## Features

**For students**

- Learning library covering different cybersecurity domains (demo content for now)
- Levels that unlock one at a time, with random questions in every attempt
- A separate Docker lab, with its own address, for each question that needs one
- Answers checked immediately, with a countdown kept by the server

**For administrators**

- Level builder with questions, marks and downloadable files
- Default and omitted questions, for everyone or for chosen students
- Lab images picked from the server, or built there from an uploaded `.zip`
- Attendance, test start, and live monitoring of every attempt
- Live output of running labs, and saved output of finished ones
- Bulk student import and administrator accounts, which can be suspended or change role
- An audit log of administrator actions

**Security**

- Google sign-in limited to the college's Workspace domain, for accounts that already exist
- Access, timing and scoring enforced by the server
- Expected answers stored only as keyed hashes and never sent to a browser

## How it works

```mermaid
flowchart LR
    B[Browser<br/>React client] -->|REST API| A[Go API]
    A --> D[(MySQL)]
    A -->|starts and removes| L[Docker labs]
    A -->|sign-in| G[Google]
    B -. student attacks the lab .-> L
```

1. A student opens the test portal. An administrator takes attendance and starts the test.
2. The server deals random questions and starts a lab for each one that needs it.
3. The student submits answers until they finish, time runs out, or an administrator ends the attempt.
4. The labs are removed. Passing unlocks the next level; otherwise the student can retake it after 24 hours.

## Built with

| Part | Technology |
| --- | --- |
| Client | React 19, TypeScript, Vite, Tailwind CSS 4 |
| Server | Go, Gin, MySQL 8, Docker |
| Tests | Go's test tools, Vitest, Testing Library, GitHub Actions |

## Getting started

You need:

- Go 1.26.4 or newer
- Node.js 20.19+, 22.12+ or newer
- MySQL 8
- A Google OAuth client, and a Google Workspace domain to sign in with
- Docker, only if you want to run labs

### 1. Configure the server

Create an empty MySQL database named `cyberspace`, then:

```bash
git clone https://github.com/spryzz3n/BIT-CyberSpace.git
cd BIT-CyberSpace/Server
cp .env.example .env
```

Fill in `Server/.env`. It is ignored by git; keep it that way.

| Setting | Value |
| --- | --- |
| `DATABASE_URL` | `user:password@tcp(127.0.0.1:3306)/cyberspace` |
| `GOOGLE_CLIENT_ID`, `GOOGLE_SECRET` | From your Google OAuth client |
| `GOOGLE_ALLOWED_DOMAIN` | Your Workspace domain |
| `ANSWER_HMAC_KEY` | Output of `openssl rand -hex 32`. Never change it once questions exist, or every stored answer stops matching |

In Google Cloud Console, add `http://localhost:8080/api/v1/auth/google/callback` as an authorized redirect URI.

### 2. Start the server

From `Server/`:

```bash
go run ./cmd/migrate up
go run ./cmd/api
```

Without Docker the API still runs in development, but labs stay queued.

### 3. Start the client

In a second terminal, from `Client/`:

```bash
npm install
npm run dev
```

Open <http://localhost:5173>. Use `localhost`, not `127.0.0.1`, or sign-in fails.

### 4. Add the first administrator

Accounts are never created by signing in, so add yourself to the database once:

```sql
INSERT INTO users (public_id, email, display_name, role, status)
VALUES (LEFT(REPLACE(UUID(), '-', ''), 26), 'you@your-domain.edu', 'Your Name', 'admin', 'active');
```

After that, add students and other administrators from the website.

## Running the tests

```bash
# from Client/
npm run lint
npm test

# from Server/
go vet ./...
go test ./...
```

The database tests are skipped unless you give them a database. They **empty its tables**, so use a throwaway one; its name must end in `_test`. From `Server/`, in a Bash shell:

```bash
docker run -d --rm --name cyberspace-test-mysql -p 127.0.0.1:33306:3306 \
  -e MYSQL_ROOT_PASSWORD=test -e MYSQL_DATABASE=cyberspace_test mysql:8.0

# wait about 20 seconds for MySQL to start, then
CYBERSPACE_TEST_DATABASE_URL='root:test@tcp(127.0.0.1:33306)/cyberspace_test?parseTime=true&loc=UTC' go test ./...

docker stop cyberspace-test-mysql
```

GitHub Actions runs all of this, database tests included, on every pull request.

## Project layout

| Path | Contents |
| --- | --- |
| [`Client/`](Client/README.md) | Web client |
| `Server/cmd/` | The API, the database migrator and the question importer |
| `Server/internal/` | Sign-in, assessments, levels, labs, image builds, accounts and storage |
| `Server/migrations/` | Database schema |
| [`deploy/`](deploy/README.md) | Production setup with nginx and systemd |

## Documentation

- [Project overview](cyberspace.md): who uses it and what works today
- [Roadmap](ROADMAP.md): what we plan to add, and why
- [Product rules and terms](Client/docs/PROJECT_CONTEXT.md)
- [Server program flows](Server/docs/PROGRAM_FLOWS.md): requests traced from browser to database
- [Client architecture](Client/docs/FRONTEND_ARCHITECTURE.md) and [routes](Client/docs/ROUTES.md)
- [Deployment guide](deploy/README.md)

## Current limitations

- Learning materials are demo data, and lesson progress is lost on refresh.
- Bookings are arranged outside the platform.

## Contributing

Branch from `imported-code` and open a pull request into it. Merge once the **Server**, **Client** and **Deploy script** checks pass.
