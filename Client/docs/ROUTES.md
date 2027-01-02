# Route Reference

Last reviewed: 2026-12-22

Routes are defined in `src/routes/AppRoutes.tsx`. API paths below are relative to `/api/v1`.

## Public

| Route | Purpose | API calls |
| --- | --- | --- |
| `/login` | Start Google sign-in | `GET /auth/google` (full-page navigation) |
| `/unauthorized` | Explain a role mismatch | None |
| `/` | Redirect to the role's landing page, or to `/login` | None |
| Any other path | Not-found page | None |

Every page load calls `GET /me` to find the signed-in user. Signing out calls `DELETE /auth/session`.

## Student

| Route | Purpose | API calls |
| --- | --- | --- |
| `/student` | Redirect to `/student/learning` | None |
| `/student/learning` | Levels of the learning library with saved progress | `GET /learning` |
| `/student/learning/:levelId` | Open a level's materials and tick them off | `GET /learning`, `PUT /learning/materials/:id` |
| `/student/assessments` | See the current level, cooldown and attempt history | `GET /student/assessment` |
| `/student/lobby` | Test portal: wait for attendance and the start | `POST /student/lobby/heartbeat`, `DELETE /student/lobby` |
| `/student/attempts/:attemptId` | Workspace: questions, files, lab addresses, answers, timer | `GET /student/attempts/:id`, `POST …/answers`, `POST …/finish`, `GET …/questions/:questionId/pcap`, `GET …/files/:fileId` |

In production, `/api/v1/student/` is reachable only from the lab network. Elsewhere the API answers `403 lab_only`.

## Administrator

| Route | Purpose | API calls |
| --- | --- | --- |
| `/admin` | Redirect to `/admin/monitoring` | None |
| `/admin/monitoring` | Test portal, live attempts and results | `GET /admin/lobby`, `POST /admin/lobby/attendance`, `DELETE /admin/lobby/attendance/:studentId`, `POST /admin/lobby/start`, `GET /admin/attempts`, `GET /admin/attempts/:id`, `POST …/end`, `POST …/revoke`, `POST …/questions/:questionId/lab/restart` |
| `/admin/labs` | Running labs with their output | `GET /admin/labs?search=`, `GET /admin/labs/:id/output` |
| `/admin/logs` | Log analysis: attempts by student | `GET /admin/logs?search=` |
| `/admin/logs/:attemptId` | One attempt: its activity, and each lab's log on its own | `GET /admin/logs/:id`, `GET /admin/labs/:id/output`, `GET /admin/labs/:id/log` |
| `/admin/levels` | List and create levels | `GET /admin/levels`, `POST /admin/levels` |
| `/admin/levels/:levelId` | Edit a draft level, its questions and files; publish, unpublish or delete it | `GET`, `PUT` and `DELETE /admin/levels/:id`, `POST …/publish`, `POST …/unpublish`, the `…/questions`, `…/rules`, `…/capture` and `…/files` routes, `GET /admin/lab-images`, and the `/admin/lab-builds` routes for building images |
| `/admin/assessments` | Redirect to `/admin/levels`, where the question bank moved | None |
| `/admin/materials` | Manage the learning library; separate from test levels | `/admin/learning` and below |
| `/admin/students` | Search records, import an `.xlsx` list, suspend or reactivate students, and make one an administrator | `GET /admin/students`, `POST /admin/students/import`, `PUT /admin/accounts/:id/status`, `PUT /admin/accounts/:id/role` |
| `/admin/administrators` | List, add, suspend and reactivate administrators, and make one a student | `GET /admin/admins`, `POST /admin/admins`, `PUT /admin/accounts/:id/status`, `PUT /admin/accounts/:id/role` |

## Redirects and permissions

- Guards wait for `GET /me` before redirecting, so a refresh does not send a signed-in user to `/login`.
- A signed-out user is sent to `/login`. After Google sign-in, they arrive at their role's landing page.
- A user who opens the other role's route is sent to `/unauthorized`.
- The server checks the session and role on every request, whatever the client shows.
