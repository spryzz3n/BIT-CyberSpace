# CyberSpace

CyberSpace is a college platform for cybersecurity learning and practical assessment. Students study security topics and sit supervised, hands-on assessments against isolated lab containers. Staff manage accounts, build assessment levels, and run and monitor each sitting.

## Who uses it

- **Students** browse learning materials and take level assessments: they wait in the test portal, analyse files, attack their own lab target, and submit answers.
- **Administrators** import students, add other administrators, build and publish levels, take attendance, start tests, and end or revoke attempts.

Accounts are created only by administrators (the first one is added directly in the database). Everyone signs in with a Google account on the college's Workspace domain.

## How an assessment works

1. The student opens the test portal. An administrator sees them online, takes attendance, and starts the test.
2. The server deals random questions from the student's next level. Level 1 deals one Wireshark and one Nmap question; levels made in the level builder deal a set number of scenario questions.
3. Each question that has a lab gets its own Docker container with its own address on the lab network.
4. The server checks each answer as it is submitted and keeps the score and the deadline.
5. The attempt ends when the student finishes, time runs out, or an administrator ends or revokes it. Its labs are then removed.
6. Passing unlocks the next level. Otherwise the student waits 24 hours before retaking it.

CyberSpace is for authorized college training only. The server enforces access, scoring and lab operations. Expected answers are stored only as keyed hashes and are never sent to a browser.

## Project state

| Area | State |
| --- | --- |
| Google sign-in, sessions, roles | Working |
| Assessments, scoring, monitoring | Working |
| Level builder and file uploads | Working |
| Student import, administrator accounts | Working |
| Docker labs | Working; needs Docker on the API's host |
| Learning materials | Levels and links in the database, managed by administrators and separate from test levels. Each student's progress is saved |

Bookings are arranged outside CyberSpace; it does not store or import them.

## Repository

| Path | Contents |
| --- | --- |
| `Client/` | React and TypeScript web client: see [Client/README.md](Client/README.md) |
| `Server/` | Go API (Gin, MySQL, Docker): see [Server/docs/PROGRAM_FLOWS.md](Server/docs/PROGRAM_FLOWS.md) |
| `deploy/` | Production setup: see [deploy/README.md](deploy/README.md) |

## Next step

See [ROADMAP.md](ROADMAP.md) for what we plan to add, in order.
