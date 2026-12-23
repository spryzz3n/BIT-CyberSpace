# Frontend Architecture

Last reviewed: 2026-12-22

## Folder structure

Paths are relative to `Client/`.

```text
src/
  components/
    layout/          application shell and role navigation
    ui/              reusable interaction and feedback primitives
  features/
    auth/            authentication context
    levels/          level builder forms and tests
    users/           student import and account tests
    assessments/     student assessment tests
    learning/        learning interaction tests
    monitoring/      monitoring action tests
  hooks/             polling and countdown clock
  lib/               assessment labels, formatting, optional WebMCP bridge
  mocks/             demo learning materials, and users for tests
  pages/
    admin/           monitoring, levels, question bank, students, administrators
    student/         learning, assessments, test portal, workspace
  routes/            route tree and navigation
  services/          API clients, and the demo learning repository
  test/              shared test setup and render harness
  types/             API, domain and optional browser API types
```

## Routing

`src/routes/AppRoutes.tsx` is the route tree. `RequireAuth` redirects signed-out users to `/login`. `RequireRole` sends a user with the wrong role to `/unauthorized`. `src/routes/navigation.ts` defines each role's menu and landing page. See `ROUTES.md` for every page.

## Authentication

`AuthProvider` calls `GET /api/v1/me` on every page load. The session is in an HTTP-only cookie that JavaScript cannot read, and nothing is kept in local storage. Sign-in is a full-page navigation to the API, which redirects to Google and back.

The guards are a convenience, not a security boundary: the server checks the session and role on every request.

## Services

| File | Purpose |
| --- | --- |
| `services/api.ts` | `apiRequest` sends the cookie and turns failures into `ApiError` with the server's `code` and message |
| `services/auth.ts` | Current user, sign-in and sign-out |
| `services/assessments.ts` | Student assessments, and administrator monitoring, question bank and student records |
| `services/levels.ts` | Level builder |
| `services/users.ts` | Student import and administrator accounts |
| `services/repositories.ts` | `PlatformRepository`: learning materials from demo data |

To connect learning to the API, add an implementation of `PlatformRepository` that makes HTTP requests. Its pages already depend only on that interface.

## State and live data

- The signed-in user is in React Context. Everything else is component state; there is no global state library.
- `usePolling` reloads data on an interval and keeps the last good result if a refresh fails. The test portal and live monitoring poll every 5 seconds, and the workspace every 8.
- The server owns deadlines and scores. The student's countdown is corrected using the server time sent with each attempt.

## Components

- `AppShell` owns the sidebar, mobile drawer, top bar and page outlet.
- Pages own their search, form and dialog state and call the services.
- Dialogs and drawers restore focus and close on Escape; the drawer also traps Tab.
- Handlers passed to dialogs on polling pages must be stable (`useCallback`), because dialogs refocus when their handler changes.

## Design tokens

`src/styles.css` defines the Tailwind theme tokens and shared form, heading and surface styles. JSX uses semantic utilities such as `bg-primary` and `text-secondary` instead of hex values.

## Optional WebMCP tool

Where the browser supports `document.modelContext`, `WebMcpBridge` registers one tool that updates lesson completion in the demo learning repository. Other browsers ignore it.
