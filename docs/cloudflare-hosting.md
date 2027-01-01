# Website and APT hosting

Cloudflare Pages project `dbterm` publishes https://dbterm.shreyam1008.com.np/.
The GitHub production branch is `gh-pages`, output directory `.`, with no build
command and `SKIP_DEPENDENCY_INSTALL=true`. Deploy every change on that branch.

Keep the existing release and Website workflows: the release publishes signed
APT metadata/packages, then Website builds the matching static site and updates
`gh-pages` while preserving `apt/`. Cloudflare publishes the complete branch.
Pointing Pages at `main:site` would bypass that ordering and omit the signed
repository. Signing keys remain in GitHub Actions, not Cloudflare.

`site/public/_headers` makes APT metadata revalidate rather than use a stale
browser copy. Retain the explicit static 404, canonical metadata, package hashes
and public signing keys.

The existing `dbterm-discovery` Worker route adds discovery headers and serves
`product.md` for homepage requests accepting Markdown. Its origin fetch must
continue to work with Pages; check both normal HTML and Markdown after DNS changes.
Pages runs `site/public/_worker.js` only on `/.well-known/search` to match
keywords against links in `llms.txt`. Keep the route list narrow: APT packages,
site assets and the Markdown documents are static. `verify:live` checks search
separately because result pages have `X-Robots-Tag: noindex`.

## Verify a deployment

Check out the exact source commit named by the `site: publish …` commit on
`gh-pages`. From the repository root, with the website dependencies installed:

```sh
bun run --cwd site verify
# After Cloudflare Pages has deployed that gh-pages commit:
bun run --cwd site verify:live
```

The second command reads the **canonical site**, not a preview. It checks
direct responses, content types, indexing directives, canonical and social
metadata, HTML and structured screenshots, PNG and WebP bytes, the image sitemap,
`robots.txt`, product data and Markdown negotiation. A build ahead of production
should fail this comparison. Check the deployed commit and cache before
republishing. A pass proves availability, not search indexing. In a browser,
also try the SQLite demo and open, advance and dismiss a tour image. Verify
the [signed APT repository](apt-signing.md) separately.

## Gandaki hosting check — 29 December 2026

The [website workflow](https://github.com/shreyam1008/dbterm/actions/runs/52482996068)
published `ffde2ee` as `f637095`. All 166 files matched the build, the CNAME
was intact and the signed `apt/` tree matched `c36cc1d`. Both
[Cloudflare](https://github.com/shreyam1008/dbterm/runs/162362889580) and
[GitHub Pages](https://github.com/shreyam1008/dbterm/actions/runs/52483168596)
passed. An early check saw the old release on some routes. After deployment,
the canonical URLs served the expected metadata, nine Markdown files and
both text indexes byte for byte. `verify:live` passed for eight pages, 73
images, the sitemap and crawler policy.

Chrome 159 followed six SQLite relationships and retraced them, compared
fields, reopened the selected cell and checked touch input. A refused
delete left 340 orders intact. The animated background paused offscreen
and resumed on return. The comparison and performance links fit and took
keyboard focus at 320, 390 and 1440 px. The screenshot tour also worked
with JavaScript off. HTTP redirected through Cloudflare to HTTPS. GitHub
still reported `https_enforced: false` with no certificate state, so direct
custom-domain HTTPS fallback remains unverified.

## Hosting check — 29 December 2026

The [Trishuli build](https://github.com/shreyam1008/dbterm/actions/runs/52469415570)
published `b560160` as `a194907`. All 166 site files matched the local build,
along with the expected custom domain. The `apt/` tree matched the preceding
`5455292` publication. The combined deployment superseded the APT-only Pages
run. Both [Cloudflare](https://github.com/shreyam1008/dbterm/runs/162317519104)
and [GitHub Pages](https://github.com/shreyam1008/dbterm/actions/runs/52469514755)
completed successfully.

`verify:live` checked eight HTML pages, 73 images, the sitemap, crawler
policy, product metadata and Markdown negotiation. All nine Markdown files,
`product.json`, `llms.txt` and `llms-full.txt` matched the build byte for byte.
Chrome 159 loaded SQLite on demand, followed six relationships and restored
the original selection on return. A rejected delete left all 340 orders in
place. The animation paused behind the header and resumed on return.
Gallery navigation, image decoding and focus restoration passed at 1440,
390 and 320 px. The screenshot tour also worked with JavaScript disabled.

HTTP redirected to HTTPS through Cloudflare. GitHub's API continued to
report `https_enforced: false` without a certificate state. Direct GitHub
custom-domain HTTPS fallback remains unverified.

## Hosting check — 19 December 2026

The [Sunkoshi build](https://github.com/shreyam1008/dbterm/actions/runs/50511129793)
published `f7c96f9` as `01a82d5`. All 166 files matched the local build.
The custom domain and the complete signed `apt/` tree from `5d902fb` were
preserved. [Cloudflare](https://github.com/shreyam1008/dbterm/runs/155855931673)
and [GitHub Pages](https://github.com/shreyam1008/dbterm/actions/runs/50511216928)
deployed the combined site and repository. The canonical site passed
`verify:live` for eight pages, 73 images, sitemap, robots, product metadata
and Markdown content negotiation.

With reduced motion in Chrome 159 at widths 390, 1440 and 1920, only the
hero WebP loaded from the screenshot set. Initial decoded subresources
totaled 244,018 bytes on the live origin, including edge scripts. Compare
like-for-like [local builds](reviews/homepage-performance.md) to isolate
the format change. SQLite loaded only on demand. The six-hop journey,
return state, touch controls and rejected delete all passed. With motion
enabled the background stopped behind the sticky header and resumed on
return. Gallery wraparound and focus restoration passed on Home, Features
and Backup. The full-size PNG link also worked without JavaScript.

The public HTTP address redirected to HTTPS (301). GitHub's Pages API
reported `built`, `https_enforced: false` and no certificate state.
Keep Cloudflare in front of the site. Direct HTTPS fallback through GitHub
remains unverified.

## Hosting check — 13 December 2026

GitHub Pages was disabled on 9 September, but the repository again reports a
Pages source of `gh-pages` at `/`. Both [Cloudflare Pages](https://github.com/shreyam1008/dbterm/runs/145979134698)
and [GitHub's deployment](https://github.com/shreyam1008/dbterm/actions/runs/47616895269)
succeeded for `fec5a60`. The custom domain, `dbterm.pages.dev` and that
Cloudflare preview served identical sitemap, status and signed `InRelease`
bytes. The preview returned `X-Robots-Tag: noindex`. Public HTTP redirected
to HTTPS and the homepage returned HTML or `product.md` according to `Accept`.
The demo returned ten orders and the literal `नेपाल` under the live edge scripts.
In a separate local simulation, the production Rocket Loader script ran on
transformed development HTML. The viewer opened, wrapped in both directions,
decoded the next image and restored focus on Escape on the homepage, Features
and Backup. With scripts disabled, the link still opened the full-size PNG.

The [Arun website workflow](https://github.com/shreyam1008/dbterm/actions/runs/49131709554)
published `f4219e7` as `dc31f86` on top of the signed APT commit `1e81486`.
[Cloudflare](https://github.com/shreyam1008/dbterm/runs/151136450251) and
[GitHub Pages](https://github.com/shreyam1008/dbterm/actions/runs/49131767851)
both deployed it. `verify:live` passed for the eight HTML pages, 37 PNGs,
sitemap, crawler policy, product data and Markdown. In Chrome, the public
background animated before SQLite loaded and paused offscreen. The demo
returned `नेपाल` and ten orders, rejected a delete and still counted ten.
The gallery opened and wrapped in both directions on Home (1440 px),
Features (390 px) and Backup (320 px), decoded the images and returned
focus on Escape. The direct full-size link worked without JavaScript.

GitHub's separate Pages API reported `errored`, `https_enforced: false` and
a `bad_authz` certificate expired on 14 November. The legacy `github.io/dbterm/features/`
redirect passed through HTTP. Neither a successful deployment nor Cloudflare's
valid public certificate establishes that GitHub can serve as a direct TLS
fallback. Keep the working proxy. Before any hosting change, confirm the
actual DNS target and Worker route in Cloudflare, the fallback certificate,
path redirects, canonical metadata and signed packages. A DNS toggle alone
is not a rollback.
