# dbterm marketing, domain, and search plan

Status: original launch plan; positioning and listing copy refreshed 13 December 2026

Owner: Shreyam Adhikari (`@shreyam1008`)  
Baseline: dbterm v0.6.4, 15 August 2026

Execution status and exact public links are maintained in [distribution-log.md](distribution-log.md).

## The decision

Use **`https://dbterm.shreyam1008.com.np/`** for product, package and directory links. The site builds at `/`. Cloudflare Pages publishes the `gh-pages` branch, including signed APT metadata. Use the [hosting runbook](cloudflare-hosting.md) for the current proxy, deployment checks and legacy GitHub Pages certificate status.

Why this choice:

- `dbterm.shreyam1008.com.np` reads as a real product owned by Shreyam, not a temporary documentation path.
- The existing personal site already identifies Shreyam and links to dbterm, so the subdomain strengthens a real relationship instead of inventing a separate anonymous brand.
- The canonical domain can stay stable across hosting changes. Keep `pages.dev` and `github.io` URLs out of listings and sitemaps.
- A dedicated `dbterm.com.np` or unrelated new domain is not needed now. A keyword in a domain is not a ranking shortcut, and another domain would split identity and maintenance.

## Current position

### What is already strong

- One fast static site with HTTPS, mobile layouts, crawlable HTML, accessible navigation, unique page titles and descriptions, favicons, Open Graph/Twitter metadata, canonical links, `robots.txt`, and an XML sitemap.
- Clear current product architecture: server-first connections, data workspace, local operations, and backup/recovery.
- A browser demo that lets visitors try the interaction model without installing or signing up.
- Specific feature, backup, guide, comparison, and open-source pages rather than one generic landing page.
- Accurate `SoftwareApplication`, `SoftwareSourceCode`, `WebSite`, FAQ, Article, and breadcrumb JSON-LD where relevant.
- Current release/install links and honest support boundaries for every database engine.
- A public MIT repository, CI, release artifacts, APT publishing, cross-platform binaries, and detailed operator documentation.
- Explicit creator identity: Shreyam Adhikari / `@shreyam1008` in the README, visible footer, metadata, and structured data.
- A custom 404 page that returns users to current documentation.

### What is missing or underdeveloped

- Comparable Web and Image measurements after the 13 December tour deployment. Search Console previously discovered eight pages; verify Bing separately.
- A stable acquisition baseline: track non-branded impressions, clicks, referral sources and release asset downloads separately. Downloads include automated activity.
- The [social preview](../site/public/media/dbterm-terminal-database-explorer.png) is verified on GitHub and the public website. A current short demo GIF is still pending.
- High-intent, problem-solving guides for individual workflows. The site explains features well, but has little content matching searches such as “backup remote PostgreSQL to local folder” or “terminal MySQL client list all databases.”
- Keep existing directory listings and the [portfolio case study](https://shreyam1008.com.np/log/building-dbterm/) aligned with released features.
- Testimonials or attributable user quotes. Do not manufacture ratings or reviews for structured data.

On 13 December the live title changed from “dbterm — Terminal SQL Client and Database Browser” to “dbterm — Terminal Database Explorer & SQL Client.” Google chooses when and how to refresh title links and snippets.

## Positioning that should remain consistent

### Category

**Open-source terminal database explorer and SQL client.**

“SQL client” is still a useful discovery phrase, but it is no longer the whole product category. “Database management platform” is too broad. “Backup tool” alone hides the daily data workspace.

### Primary message

> Browse a database, follow related rows and check what changed after a deploy.

### One-sentence description

> dbterm is a keyboard-first terminal database explorer for PostgreSQL, MySQL/MariaDB, SQLite, Turso and Cloudflare D1 with a read-only results grid, row-level checkpoint comparisons and scheduled backups.

### The differentiators to repeat

1. PostgreSQL/MySQL connections can start at server scope; the database name is optional.
2. One focused keyboard workflow covers objects, queries, typed filters, relationship navigation, import, and streamed export.
3. Local and remote sources can back up to absolute local or OS-mounted storage through the same verified pipeline.
4. A small native OS agent keeps scheduled jobs running after the TUI closes.
5. Backup artifacts are staged privately, verified, optionally compressed/encrypted, hashed, retained conservatively, inspected by content, and restored through explicit guards.
6. A named checkpoint compares rows before and after an operation. The saved report shows net changes, not a replay of every statement or a restore point.

### Claims not to make

- Do not say “fastest,” “lightest,” “most secure,” “production-proof,” or “best DBeaver alternative” without a repeatable benchmark or external evidence.
- Describe recovery as **recognized SQLite SQL → isolated local SQLite with `sqlite3`**. Expanded D1 detection and the scrollable review require v0.14.0 or newer. No hosted write-back. Link to the [recovery drill](https://dbterm.shreyam1008.com.np/backup/#tour-recovery). A verified hash does not establish faithful source values: D1 native exports can alter large integers and mixed line breaks. Local Miniflare and libSQL drills do not establish hosted parity.
- Do not call local or cloud-source backup “zero configuration”; official database clients may be required.
- Do not advertise new rclone backup generation or remote retention. Both fail closed until a destination-specific copy layer can meet the immutable-publication and version-aware-deletion contracts.
- Do not say credentials are encrypted at rest. They are stored in private per-user files/catalog state and redacted from output.
- Do not present a synthetic comparison score or misrepresent competitors.

## Post-publication checks

1. Follow the [deployment checks](cloudflare-hosting.md#verify-a-deployment) against the published commit. Keep the canonical host consistent in the README, metadata, packages and portfolio.
2. Inspect `/`, `/features/` and `/backup/` in Google Search Console. Check the selected canonical, rendered captions and image resources, then submit the updated sitemap. Request a recrawl once for materially changed pages.
3. Verify the canonical property in Bing Webmaster Tools and submit the sitemap there.
4. Compare equal 28-day windows for Web and Image search separately. Record the landing page, query, clicks, impressions and any indexing exclusions. Count unique image URLs separately from repeated placements. Keep historical checks in the [distribution log](distribution-log.md).

## Technical search plan

### Ship and maintain

- One concise, descriptive title and one unique meta description per public page.
- One visible H1 that agrees with each page’s subject.
- Self-referencing canonicals and only canonical URLs in the sitemap.
- Crawlable internal links between homepage, Features, Backup Center, Guide, comparison, and new guides.
- Descriptive anchors such as “PostgreSQL backup guide,” not repeated “click here” text.
- `SoftwareApplication`/`SoftwareSourceCode` data with the actual creator, operating systems, license, current version, download URL, and price `0`.
- Breadcrumb JSON-LD for new guide/article pages.
- Release/guide Article JSON-LD only when the visible page contains the matching author and date.
- A current 1280×640 social card and a sharp product screenshot near relevant explanatory text.
- Good Core Web Vitals targets at the 75th percentile: LCP ≤2.5s, INP <200ms, CLS <0.1.

### Validate after every material site change

- Astro type check and production build.
- Internal links and HTTP status codes.
- Mobile and desktop screenshots.
- Google Rich Results Test and Schema Markup Validator.
- Search Console URL Inspection for rendered HTML, canonical, and resources.
- Lighthouse accessibility, performance, SEO, and best-practice checks; treat scores as diagnostics, not marketing claims.
- `robots.txt` sitemap URL and all sitemap URLs.

### Do not spend time on

- Meta keywords. Google does not use them.
- Repeating keywords unnaturally in headings, footers, alt text, or the domain.
- An `llms.txt` file as an SEO tactic. It can be considered later as an agent-facing convenience, but it has no established Google ranking benefit.
- Fake review/rating markup. Google’s SoftwareApplication rich result requires a real review or aggregate rating in addition to the offer; no rating is better than an invented one.
- Hundreds of generated “X alternative” or per-city/per-engine pages with substantially duplicated text.
- Submitting unchanged URLs to indexing services on every commit.

## Content that can earn search traffic

Publish original, tested workflow guides. Each should contain real commands, supported versions, prerequisites, screenshots, failure modes, security limits, and a link to the exact implementation/documentation. Do not turn these into thin doorway pages.

| Priority | Proposed URL | Search intent and angle |
| --- | --- | --- |
| P0 | `/guides/remote-postgresql-backup-local-mounted/` | Back up reachable PostgreSQL to a local or OS-mounted folder; explain agent PATH, `pg_dump`, encryption, inspection, and restore drill. |
| P0 | `/guides/mysql-list-databases-without-default/` | Connect to MySQL without knowing a database name, browse account-visible databases, choose an optional default, and avoid sudo/database-password confusion. |
| P0 | `/guides/sqlite-backup-and-restore/` | Consistent snapshot, private staging, pre-restore copy, snapshot vs SQL restore, and filesystem safeguards. |
| P1 | `/guides/database-backup-agent-systemd-launchd-windows/` | Explain desktop/user vs server/system scheduling and when each scope is correct. |
| P1 | `/guides/encrypted-database-backups-age/` | End-to-end threat model, X25519 recipient/key custody, compression order, independent off-site copies, and recovery test. |
| P1 | `/guides/terminal-sql-client-workflow/` | Table pins, object palette, typed filters, foreign-key navigation, and streamed export as one practical walkthrough. |
| P2 | `/guides/cloudflare-d1-turso-backups/` | Separate D1 native export and Turso transaction-backed logical export; demonstrate an isolated SQLite recovery drill. |
| P2 | `/releases/` | Human-readable release notes with visible dates, changed workflows, upgrade notes, and links to GitHub artifacts. |

Keep the existing comparison page factual and sourced. Update the review date only when competitor facts are actually rechecked.

## Identity and association with Shreyam

Use a consistent relationship, not repetitive name stuffing:

- Product footer and README: “Created and maintained by Shreyam Adhikari · @shreyam1008.”
- JSON-LD: dbterm `author`, `creator`, and `maintainer` point to the same `Person` URL; use `sameAs` for the real GitHub profile.
- GitHub profile: pin dbterm and keep the repository About text, homepage, topics, and social preview current.
- Personal site: keep the [case study](https://shreyam1008.com.np/log/building-dbterm/) focused on design decisions and lessons, with real screenshots and a link to the full tour.
- dbterm site: link back to the personal site once in the footer/open-source page. More repeated links do not add more identity.
- Social profiles: use the same author spelling, handle, product URL, and icon.

## Earned backlinks and distribution

Backlinks are useful when they are editorially deserved and send relevant people. They are harmful or wasted when bought, automated, exchanged at scale, or dropped into unrelated threads.

### Highest-fit placements

1. **GitHub discovery** — accurate description, homepage, social preview, and topics: `terminal`, `tui`, `database`, `sql`, `postgresql`, `mysql`, `sqlite`, `turso`, `cloudflare-d1`, `database-client`, `database-backup`, `backup`, `golang`, `cross-platform`, `developer-tools`.
2. **Awesome TUIs** — follow [the existing listing update](https://github.com/rothgar/awesome-tuis/pull/1096) and verify its mirrors after merge.
3. **Terminal Trove** — locate the original email before following up with a public preview. Avoid a duplicate submission.
4. **AlternativeTo** — maintain the [existing record](https://alternativeto.net/software/dbterm/about/). DBeaver is already listed as an alternative. Only suggest relevant comparisons.
5. **Package ecosystems** — keep APT, Debian, Homebrew, Scoop, WinGet, AUR, and `pkg.go.dev` metadata consistent; these pages become durable discovery/referral surfaces when packages are accepted.
6. **Personal project case study** — the strongest controlled backlink and authorship source because it adds original context.
7. **Release coverage** — ask maintainers/newsletters that already cover terminal tools to evaluate the actual product. Provide a demo and facts; do not ask only for a link.

### Community launch order

1. `r/tui`: product/workflow post with a current recording and a specific design question.
2. `r/golang`: share in the recurring “Small Projects” thread first; discuss architecture, cross-platform agents, cancellation, or TUI testing rather than dropping only a link.
3. Show HN: launch the runnable product, not the documentation page. Be present to answer questions for several hours.
4. `r/commandline`: only after reading the current rules; recent tool posts are frequently removed. Use the required flair/format and do not duplicate the `r/tui` text.
5. `r/selfhosted`: only if the post is specifically about owning backup artifacts and running the native agent without a hosted control plane. Avoid presenting dbterm as a web-based self-hosted service.
6. Product Hunt: lower priority than HN/TUI communities for this audience. Use it after the GIF, social card, short demo, and first user quotes exist.
7. DEV Community/Hashnode/personal log: publish the technical story behind server-first connections or the verified backup pipeline; link naturally to documentation.

Reddit rules are community-specific. Disclose that you made dbterm, contribute outside your own links, do not mass-cross-post the same copy, do not send unsolicited messages, and never ask for upvotes. Reddit’s site-wide spam policy explicitly warns against repetitive exposure and accounts whose contributions are primarily links to their own business/project.

## Ready-to-use launch copy

Treat these as editable drafts. Tailor each post to the community and answer questions honestly.

### GitHub About description

> Keyboard-first terminal database explorer and SQL client for PostgreSQL, MySQL/MariaDB, SQLite, Turso and Cloudflare D1. Follow foreign keys, inspect rows, compare checkpoints and verify backups.

### SaaSHub listing update — 13 December 2026

Submitted for moderation against [v0.13.0](https://github.com/shreyam1008/dbterm/tree/v0.13.0#what-ships-today). On 29 December the [existing public listing](https://www.saashub.com/dbterm) showed the updated text and both project links:

> Terminal database explorer and SQL client with row-level change tracking and scheduled backups.
>
> dbterm is an open-source terminal database explorer for PostgreSQL, MySQL/MariaDB, SQLite, Turso and Cloudflare D1. It runs on Linux, macOS and Windows.
>
> Browse tables, follow a foreign key to a related row, filter results and export matching records to CSV. The results grid is read-only. A separate SQL editor uses the permissions of the connected database account.
>
> Use Change Profiler to compare rows before and after an import or deployment. A checkpoint reports net changes; it does not undo them. For recovery, create an instant or scheduled backup, check its manifest and verify a restore on an isolated target. Built-in restore supports PostgreSQL, MySQL/MariaDB and local SQLite.

### Show HN

Title:

> Show HN: dbterm – a terminal database workbench with a native backup agent

Body:

> I built dbterm because I wanted the database loop to stay in one terminal: save a PostgreSQL/MySQL server login, browse every database that account can access, query and inspect data, follow foreign keys, filter/export rows, and then protect the same local or remote source without introducing a hosted control plane.
>
> Backup Center creates verified artifacts on local or mounted storage. Its native agent runs schedules after the terminal closes. Separate copy jobs support local copies, SFTP pushes and pulls, and rclone pulls. Restore targets PostgreSQL, MySQL/MariaDB and local SQLite.
>
> It is MIT-licensed, ships as one binary for Linux/macOS/Windows on amd64/arm64, and the website has a real in-browser SQLite demo. I would especially value feedback on the server-first connection model and the backup/restore safety boundaries.

### `r/tui`

Title:

> I built dbterm: one TUI for server-wide DB browsing, typed data work, and scheduled backups

Body outline:

1. Lead with the short GIF, not a wall of text.
2. Explain the problem: a saved MySQL/PostgreSQL login should not require remembering a database name.
3. Show the workflow: browse databases → pin a table → typed filter/FK jump → instant or scheduled backup.
4. State the five engines and the narrower three-engine restore scope.
5. Ask one real question: “Does Space-to-pin feel discoverable in the Tables context, or would you expect another key?”
6. Link to GitHub first and the feature map second.

### `r/golang` Small Projects comment

> I have been building dbterm, a cross-platform database TUI and backup agent in Go. The interesting engineering work recently has been keeping foreground queries/imports/exports cancellable without stale results winning races, and sharing one transactional backup catalog between the TUI, CLI, and OS-managed agent. Backups are serialized with leases and publish verified artifacts without clobbering existing files. It supports PostgreSQL, MySQL/MariaDB, SQLite, Turso, and D1; restore currently targets PostgreSQL, MySQL/MariaDB, and local SQLite. Repo: https://github.com/shreyam1008/dbterm — I would welcome feedback on the package boundaries and agent model.

### Terminal Trove fields

Tagline:

> A keyboard-first database workbench and backup agent for five SQL targets.

Description:

> Browse databases behind a saved server login, run SQL, follow foreign keys, compare checkpoints and schedule verified backups to local or mounted storage from one cross-platform TUI.

Standout features:

> Server-first PostgreSQL/MySQL discovery; typed filters and foreign-key navigation; OS-managed backup jobs with compression, age encryption, retention, inspection, alerts, and guarded restore.

Who it is for:

> Terminal-first developers and small operators who want daily SQL exploration and owned database backups without a heavyweight desktop client or hosted backup control plane.

### Product Hunt

Name: `dbterm`  
Tagline: `Connect, query, operate, and protect databases from one terminal.`

Maker comment opening:

> I built dbterm to make a saved database connection useful beyond one database and one query screen. It now combines server-wide discovery, a typed keyboard data workflow, local service operations, and an OS-managed backup pipeline in a single open-source binary.

### Personal/LinkedIn post

> I built dbterm to follow related rows, check what changed after a deployment and schedule verified backups from one terminal. It is open source and runs on Linux, macOS and Windows: https://github.com/shreyam1008/dbterm

## Assets to prepare before the public launch

1. A 15–25 second GIF at readable terminal scale:
   - select saved server;
   - browse accessible databases;
   - open one without creating another login;
   - type to find and Space-pin a table;
   - apply a typed filter or follow a foreign key;
   - open instant backup / Backup Center;
   - end on verified artifact history.
2. [1280×640 social image](../site/public/media/dbterm-terminal-database-explorer.png): real grid and checkpoint crops. To refresh with website dependencies installed, run `google-chrome --headless --hide-scrollbars --window-size=1280,640 --screenshot="$PWD/site/public/media/dbterm-terminal-database-explorer.png" "file://$PWD/site/scripts/social-preview.html"` from the repository root. Inspect the crops after any recapture. Upload separately in GitHub repository settings.
3. Select current images from the [paired tour](../README.md#screenshot-tour) and keep the build label visible.
4. One simple architecture diagram: source → private native dump → verify → compress/encrypt → hash/publish → retain/notify → inspect/restore.
5. A two-minute narrated demo for YouTube and the personal project page. Show limitations as well as the happy path.

Do not use old screenshots anywhere in the launch materials. Do not hide important behavior behind a stylized mockup; at least one asset should show the real terminal.

## Measurement without invasive telemetry

dbterm should not add CLI usage telemetry merely for marketing. Measure the public surfaces:

### Weekly scorecard

| Metric | Source | Why it matters |
| --- | --- | --- |
| Non-branded impressions, clicks, CTR, average position | Google Search Console | Shows whether problem/feature pages are being discovered. |
| Indexed canonical URLs and crawl errors | Search Console + Bing Webmaster Tools | Catches migration and technical failures. |
| Landing pages and referring sites | Privacy-respecting web analytics or Cloudflare Web Analytics | Separates search, directory, community, and personal-site traffic. |
| Release asset downloads by OS/architecture | GitHub Releases API | Better adoption signal than page views alone; account for updater downloads. |
| Stars, forks, watchers, issues, first-time contributors | GitHub | Community interest and product feedback, not vanity ranking. |
| Install-copy clicks, GitHub clicks, guide→release clicks | Website events | Measures whether documentation helps users move forward. |
| Backup/connection issue themes | GitHub issues/discussions | Guides product documentation and future content. |

Record a baseline before a launch and review 7, 30, and 90 days later. Use campaign parameters only for distinct campaigns; canonical URLs should remain clean.

### Initial targets (directional, not promises)

- 100% of intended pages indexed on the canonical domain with no duplicate-host canonicals.
- First 10 relevant referring domains earned through packages, directories, personal writing, and editorial mentions—not bought links.
- Three high-intent guides published and updated against the current release.
- At least five substantive user conversations/issues that reveal workflow needs.
- Improving non-branded search impressions month over month; do not optimize solely for stars.

## 30 / 60 / 90 day execution

### Days 0–7: foundation

- [x] Rewrite homepage and README around the full current product.
- [x] Add Features, backup routing/pipeline, complete sitemap, current metadata, creator identity, and custom 404.
- [x] Update GitHub description and topics.
- [ ] Verify the published image sitemap in Google Search Console and Bing Webmaster Tools.
- [ ] Capture baseline search/referral/release metrics.
- [x] Prepare the social image and paired terminal screenshots.
- [ ] Create the short workflow GIF.
- [x] Verify `shreyam1008.com.np` in GitHub Pages account settings and prepare the DNS record.

### Days 8–30: canonical domain and launch

- [x] Execute the custom-domain runbook in one controlled window.
- [x] Publish the case study at `/log/building-dbterm/` and update the GitHub repository homepage.
- [x] Submit to Awesome TUI and email the Terminal Trove curator. [Awesome TUI’s database directory](https://awesometui.com/database) lists dbterm. Follow up on Terminal Trove in the original thread.
- [ ] Publish the remote PostgreSQL backup and server-first MySQL guides.
- [x] Publish the tailored `r/tui` project post.
- [ ] Wait for moderator approval of the submitted `r/golang` post; do not repost while pending.
- [ ] Publish to `r/selfhosted` only when there is a genuinely tailored backup-ownership angle; no current submission was found.
- [ ] Run Show HN only when the demo assets and first-run docs are polished.

### Days 31–60: proof and useful content

- [ ] Publish SQLite restore and native-agent guides.
- [x] Verify the [public AlternativeTo listing](https://alternativeto.net/software/dbterm/about/) and existing screenshots.
- [ ] Turn repeated support questions into FAQ/guide improvements.
- [ ] Add real, attributable user quotes only with permission.
- [ ] Check canonical migration, redirects, coverage, Core Web Vitals, and referral quality.

### Days 61–90: repeatable release marketing

- [ ] Establish a release-note template: problem, visible change, upgrade note, safety boundary, screenshot, install link.
- [ ] Publish one technically substantial story per meaningful release, not a promotional post for every patch.
- [ ] Pitch terminal/database newsletters using a demo and unique technical angle.
- [ ] Decide on Product Hunt based on asset quality and actual user proof.
- [ ] Review which channels produced downloads, feedback, and contributors; stop the ones producing only low-quality clicks.

## Non-negotiable “do not” list

- Do not buy backlinks, stars, votes, reviews, directory packages, or “guest post” links that pass ranking credit.
- Do not automate comments, DMs, Reddit posts, directory submissions, or link exchanges.
- Do not ask friends to upvote Show HN, Reddit, or Product Hunt.
- Do not post the same launch copy to many communities on the same day.
- Do not invent users, testimonials, ratings, download counts, benchmarks, or security claims.
- Do not create a second indexed copy of the site.
- Do not switch canonical domains before DNS, HTTPS, base paths, redirects, Search Console, and rollback are ready.
- Do not make marketing copy broader than the actual engine/restore support.
- Do not let release marketing outrun support capacity; be present where the product is posted.

## Research sources

- [Google SEO Starter Guide](https://developers.google.com/search/docs/fundamentals/seo-starter-guide)
- [Google title-link guidance](https://developers.google.com/search/docs/appearance/title-link)
- [Google snippet/meta-description guidance](https://developers.google.com/search/docs/appearance/snippet)
- [Google sitemap guidance](https://developers.google.com/search/docs/crawling-indexing/sitemaps/build-sitemap)
- [Google site-move guidance](https://developers.google.com/search/docs/crawling-indexing/site-move-with-url-changes)
- [Google SoftwareApplication structured data](https://developers.google.com/search/docs/appearance/structured-data/software-app)
- [Google Core Web Vitals](https://developers.google.com/search/docs/appearance/core-web-vitals)
- [Google spam policies](https://developers.google.com/search/docs/essentials/spam-policies)
- [GitHub Pages custom-domain guidance](https://docs.github.com/en/pages/configuring-a-custom-domain-for-your-github-pages-site/managing-a-custom-domain-for-your-github-pages-site)
- [GitHub Pages domain verification](https://docs.github.com/en/pages/configuring-a-custom-domain-for-your-github-pages-site/verifying-your-custom-domain-for-github-pages)
- [GitHub repository topics](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/classifying-your-repository-with-topics)
- [GitHub repository social preview](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/customizing-your-repositorys-social-media-preview)
- [Bing Webmaster Tools](https://www.bing.com/webmasters/help)
- [Bing IndexNow](https://www.bing.com/webmasters/help/indexnow-0z209wby)
- [Reddit spam policy](https://support.reddithelp.com/hc/en-us/articles/360043504051-Spam)
- [Show HN guidelines](https://news.ycombinator.com/showhn.html)
- [Product Hunt launch guide](https://www.producthunt.com/launch)
- [Terminal Trove submission criteria](https://terminaltrove.com/post/)
- [Awesome TUIs](https://github.com/rothgar/awesome-tuis)
- [AlternativeTo submission FAQ](https://alternativeto.net/faq/#add-a-new-application)
