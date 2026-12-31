# Project Context

Last reviewed: 2026-12-22

## Product goal

CyberSpace is a college platform for authorized cybersecurity education. Students prepare with structured material, then sit supervised practical assessments. Administrators control accounts, assessment content and every sitting.

## Roles

- **Student:** learning materials, assessments, the test portal and the attempt workspace.
- **Administrator:** monitoring, levels, question bank, student records and administrator accounts.

A user has one role and cannot open the other role's pages. There is no separate instructor role.

An administrator can make a student an administrator, or the reverse, but cannot change their own role. The account is signed out and uses the new role from the next sign-in. Its student profile and results are kept, and attendance not yet used is withdrawn. The role cannot change during a test.

## Assessment rules

- Students take published levels in order. Passing a level unlocks the next.
- Attendance can be taken only while the student has the test portal open, and is valid for 4 hours.
- An administrator starts the test. The timer starts at that moment and the server owns it.
- **Level 1** was imported. It deals one random Wireshark and one random Nmap question and has a fixed pass score. Unpublishing it once makes it a built level: it keeps its questions, labs, results and pass mark (as a percentage), and can be edited.
- When a level has questions of several types (Wireshark, Nmap, Scenario), each student's questions are spread evenly over the types. Default questions come first.
- **Built levels** deal a set number of random scenario questions. The pass mark is a percentage of the marks dealt.
- Any question of a built level can be made a default, which is always dealt, or omitted, for all students or for chosen ones. A student's own setting beats the one for everyone. The rest are dealt at random. This can be changed on a published level and applies to tests started afterwards.
- An answer is right or wrong; matching ignores case and surrounding spaces. Submissions are limited to 20 per minute per attempt.
- A student who does not pass, or whose attempt is revoked, waits 24 hours before retaking the level.
- A question's lab image must already be on the server, or be built there from an uploaded `.zip`. This is checked when the question is saved and again when the level is published.
- A built level can be edited only as a draft, so a published one is unpublished first. Nobody can start it until it is published again.
- If students have taken the level, unpublishing copies it to a new version. Attempts, even those still running, keep the version they were taken with.
- A built level can be deleted unless a student is taking it at that moment. If it has student records, those stay and only the level disappears.

### Student status

| Status | Meaning |
| --- | --- |
| Eligible | May enter the test portal for their next level |
| In progress | Has a running attempt |
| Cooldown | Waiting to retake a level |
| Completed | Has passed every published level |
| Unavailable | No level is published |

### How an attempt ends

| Cause | Scored? |
| --- | --- |
| Student finishes | Yes |
| Time runs out | Yes |
| Administrator ends it | Yes |
| Administrator revokes it (reason required) | No; counts as not passed |

## Terminology

- **Level:** one step in the assessment sequence, with its bank of questions.
- **Question:** a task dealt to a student. It has one or more answers to find, called flags, each worth marks.
- **Attempt:** one student's sitting of a level.
- **Test portal (lobby):** the page a student keeps open until the test starts.
- **Attendance:** an administrator's approval for a student in the portal to sit the test.
- **Lab:** the Docker container a student attacks for one question. It has its own address on the lab network.
- **Booking:** a slot arranged outside CyberSpace. The platform does not store it.

## Design principles

- A calm operations console: white surfaces on a slate background, with royal blue for actions.
- Status always has text as well as color.
- Actions that start, end or revoke an attempt ask for confirmation.
- Visible keyboard focus, labeled inputs, and specific labels for destructive actions.
- Concise, professional language.

## Not built yet

- API-backed learning materials and lesson progress.
- Booking integration, notifications and email.
- Proctoring or anti-cheat features.
