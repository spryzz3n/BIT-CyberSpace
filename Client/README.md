# CyberSpace Client

The web client for CyberSpace, with separate student and administrator workspaces. It talks to the Go API in `../Server`. Only the learning library still uses demo data.

## Technology

React 19, TypeScript, Vite, Tailwind CSS 4, React Router 7, Lucide icons, and Vitest with Testing Library. Exact versions are pinned in `package.json`.

## Setup

You need Node.js 20.19+, 22.12+ or a newer supported release, and the API running (by default at `http://localhost:8080`).

```bash
npm install
npm run dev
```

Open `http://localhost:5173`. Use `localhost`, not `127.0.0.1`: it must match `FRONTEND_URL` and `CORS_ORIGIN_ALLOWED` in the server's `.env`, or sign-in and API calls fail.

To run the API, copy `Server/.env.example` to `Server/.env`, fill it in, then from `Server/`:

```bash
go run ./cmd/migrate up
go run ./cmd/api
```

The API needs MySQL and Google OAuth credentials. In development it also runs without Docker, but labs stay queued.

### API address

`VITE_API_BASE_URL` sets the API's address; the default is `http://localhost:8080`. Production builds set it to an empty value, because nginx serves the client and the API from the same origin.

## Commands

```bash
npm run dev        # start the development server
npm run lint       # run ESLint
npm run typecheck  # run TypeScript checks
npm test           # run the tests once
npm run test:watch # run the tests in watch mode
npm run build      # type-check and create the production bundle
```

`scripts/visual-qa.mjs` is out of date: it signs in through the removed demo session and visits removed pages. It needs rewriting before use.

## Signing in

Sign-in uses Google, limited to the college's Workspace domain. There are no demo accounts or passwords. The account must already exist: students are imported on the Students page and administrators are added on the Administrators page. The first administrator is added directly to the `users` table.

The session is an HTTP-only cookie set by the API. Route guards here are for navigation only; the server checks every request.

## Current limitations

- Learning materials come from `src/mocks/data.ts`, and lesson progress resets on refresh.
- Live pages poll the API; there are no push updates.
- Bookings are handled outside the platform.

## Documentation

- `docs/PROJECT_CONTEXT.md`: product scope, rules and terminology
- `docs/FRONTEND_ARCHITECTURE.md`: code structure and data flow
- `docs/ROUTES.md`: every page and the API calls it makes
- `docs/DECISIONS.md`: decision log
- `../Server/docs/PROGRAM_FLOWS.md`: requests traced through the server
- `docs/FRONTEND_PROGRESS.md`, `docs/BACKEND_CONTRACT_DRAFT.md`: historical, from the original prototype
