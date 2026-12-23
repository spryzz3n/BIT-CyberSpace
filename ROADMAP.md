# Roadmap

What we plan to add to CyberSpace, in order. Each item gets its own branch and pull request, with tests. Update this file when an item is finished or the plan changes.

Last reviewed: 2026-12-23

## Now: lab images from the level builder

Today an administrator types the name of a Docker image that someone has already built on the server. A wrong name is noticed only when a student's lab fails to start.

The question form will offer three choices:

- **No lab**
- **Use an image on the server:** pick it from a list or type its name.
- **Build a new image:** upload its files and let the server build it.

### Step 1: existing images

- [ ] List the images on the server, and check that a typed name exists
- [ ] Refuse to publish a level whose images are missing
- [ ] Choose one of the lab networks already set up on the server; each student's address is still assigned automatically
- [ ] Optional ports, shown to students next to the lab's address

### Step 2: building images

- [ ] Upload a `.zip` with a `Dockerfile`, its files and an optional `docker-compose.yml`
- [ ] Check the archive: size (100 MB at most), unsafe paths, links, and that it has a `Dockerfile`
- [ ] Read only the build folder, ports and environment from the YAML, and refuse privileged mode, host folders, host networking and extra permissions with a clear reason
- [ ] Queue builds and show their status and log, with retry and replace
- [ ] Start each finished image briefly, without a network, to check that it does not crash at once
- [ ] Remove unused images that CyberSpace built, and never any others

### Step 3: labs with several containers

- [ ] Support labs such as a web application with its own database

### Decisions

| Decision | Reason |
| --- | --- |
| One container per lab until step 3 | Covers most labs, and several containers need changes to the lab engine |
| Builds run one at a time, with CPU, memory and 15-minute limits, and wait while a test is running | Builds share the server with live tests and the database |
| Upload a single `.zip` | Keeps folders intact, unlike picking files one by one |
| Every build gets its own image name, such as `cyberspace/lab-12:3` | A rebuild never changes a level that is already published |
| Lab networks cannot be created from the website | A wrong setting could cut off the server or clash with college addresses |

### Risks

- The server must reach Docker Hub, or already have the base images. Check this before step 2.
- A build runs the uploaded code on the server. Only administrators can start one and it is recorded in the audit log, but an old administrator account becomes more dangerous. Suspending accounts should follow soon.
- Every student dealt a question gets the same image, so the same flag.

## Next: administrator tools

1. **Export results** to Excel or CSV, by level and date
2. **Suspend or reactivate an account.** Today this needs a database change
3. **Extra time** for one student or everyone, for when a lab or the power fails
4. **Waive the 24-hour wait** for a student whose attempt failed through no fault of their own
5. **Activity log page.** Actions are already recorded, but can only be read in the database
6. **Student detail page** with every attempt, score and lab
7. **Lab status page** with running labs, free addresses, failures and saved logs
8. **Question statistics** that show which questions are too easy, too hard or broken

## Later

- Real learning materials that administrators can edit, with saved lesson progress

## Before the first real test

- [ ] Run one test lab on the college server and check its saved log
- [ ] Set up database backups and try restoring one
- [ ] Create and publish the levels
- [ ] Do a practice run with several students at once
