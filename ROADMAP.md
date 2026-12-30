# Roadmap

What we plan to add to CyberSpace, in order. Each item gets its own branch and pull request, with tests. Update this file when an item is finished or the plan changes.

Last reviewed: 2026-12-28

## Lab images from the level builder

The question form offers three choices: no lab, an image already on the server, or a new image built from an uploaded `.zip`.

### Step 1: existing images (done)

- [x] List the images on the server, and check that a typed name exists
- [x] Refuse to publish a level whose images are missing

Not planned: choosing a lab network, because the server has only one.

### Step 2: building images (done)

- [x] Upload a `.zip` with a `Dockerfile`, its files and an optional `docker-compose.yml`
- [x] Check the archive: size (100 MB at most), unsafe paths, links, and that it has a `Dockerfile`
- [x] Read only the build folder, arguments and environment from the YAML, and refuse privileged mode, host folders, host networking and extra permissions with a clear reason
- [x] Queue builds and show their status and log, with retry
- [x] Start each finished image briefly, without a network, to check that it does not crash at once
- [x] Let administrators delete images that CyberSpace built and no question uses, and never any others

### Step 3: labs with several containers

- [ ] Support labs such as a web application with its own database

### Decisions

| Decision | Reason |
| --- | --- |
| One container per lab until step 3 | Covers most labs, and several containers need changes to the lab engine |
| Builds run one at a time, with CPU, memory and 15-minute limits, and wait while a test is running | Builds share the server with live tests and the database |
| Upload a single `.zip` | Keeps folders intact, unlike picking files one by one |
| Every build gets its own image name, such as `cyberspace/web-login:12` | A rebuild never changes a level that is already published |
| Unused images are deleted by an administrator, not automatically | A new image must not vanish before a question uses it |
| Never show a lab's ports to students | Finding the open ports is the task in some levels |
| Lab networks cannot be created from the website | A wrong setting could cut off the server or clash with college addresses |

### Risks

- The server must reach Docker Hub, or already have the base images. Check this before relying on builds.
- A build runs the uploaded code on the server. Only administrators can start one and it is recorded in the audit log, but an old administrator account becomes more dangerous. Suspend the accounts of administrators who leave.
- Every student dealt a question gets the same image, so the same flag.

## Next: administrator tools

1. **Export results** to Excel or CSV, by level and date
2. ~~Suspend or reactivate an account, or change its role~~ (done)
3. **Extra time** for one student or everyone, for when a lab or the power fails
4. **Waive the 24-hour wait** for a student whose attempt failed through no fault of their own
5. **Activity log page.** Actions are already recorded, but can only be read in the database
6. **Student detail page** with every attempt, score and lab
7. **Lab status page.** The Labs page shows running and finished labs, failures and their output. Free addresses are still missing
8. **Question statistics** that show which questions are too easy, too hard or broken

## Later

- Real learning materials that administrators can edit, with saved lesson progress

### Automatic deployment

Merging into a `deploy` branch builds a release and installs it on the college server. Work keeps merging into `imported-code`; only what is moved to `deploy` goes live.

- [ ] Run every test and build the release on GitHub, and stop if anything fails
- [ ] Let the server check for a new release and download it, because it accepts no connections from outside
- [ ] Wait until no assessment or image build is running
- [ ] Back up the database before its migrations run
- [ ] Check the site after installing, and return to the previous version if it is unhealthy
- [ ] Protect the `deploy` branch: pull requests only, passing tests, and few people who can merge
- [ ] Try it on a test server first

Set up database backups and do one release by hand before starting. Secrets stay in `/etc/cyberspace/api.env` on the server, never in GitHub. A GitHub runner on the server was considered, but it would let workflows run commands there.

## Before the first real test

- [ ] Run one test lab on the college server and check its saved log
- [ ] Set up database backups and try restoring one
- [ ] Create and publish the levels
- [ ] Do a practice run with several students at once
