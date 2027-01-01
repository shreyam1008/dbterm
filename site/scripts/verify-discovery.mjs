import { createHash } from "node:crypto";
import { readFile, readdir } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { runInNewContext } from "node:vm";
import sharp from "sharp";
import { renderTour } from "./readme-tour.mjs";

const siteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repoDir = path.resolve(siteDir, "..");
const distDir = path.join(siteDir, "dist");
const productSource = await readFile(path.join(repoDir, "product.json"), "utf8");
const siteRoot = new URL(JSON.parse(productSource).canonicalUrl);
const routes = ["", "features/", "backup/", "guide/", "first-workflow/", "compare/", "open-source/", "agents/"];

const assert = (condition, message) => {
  if (!condition) throw new Error(message);
};

const read = (root, relativePath) => readFile(path.join(root, relativePath), "utf8");
const readDist = (relativePath) => read(distDir, relativePath);
const expectedUrl = (route) => new URL(route, siteRoot).href;
const htmlPath = (route) => (route ? `${route}index.html` : "index.html");
const outputPath = (url) => {
  assert(url.pathname.startsWith(siteRoot.pathname), `local URL is outside the canonical site root: ${url.href}`);
  const relativePath = decodeURIComponent(url.pathname.slice(siteRoot.pathname.length));
  return relativePath === "" ? "index.html" : relativePath.endsWith("/") ? `${relativePath}index.html` : relativePath;
};
const attribute = (tag, name) =>
  tag.match(new RegExp(`\\b${name}=["']([^"']*)["']`, "i"))?.[1];
const tags = (html, name) => html.match(new RegExp(`<${name}\\b[^>]*>`, "gi")) ?? [];
const metaContent = (html, name) =>
  tags(html, "meta")
    .filter((tag) => attribute(tag, "name")?.toLowerCase() === name.toLowerCase())
    .map((tag) => attribute(tag, "content") ?? "");
const linksByRel = (html, rel) =>
  tags(html, "link")
    .filter((tag) => (attribute(tag, "rel") ?? "").toLowerCase().split(/\s+/).includes(rel))
    .map((tag) => ({ href: attribute(tag, "href"), type: attribute(tag, "type") }));

const releaseManifest = await read(repoDir, "cmd/dbterm/releases.txt");
const releaseGo = (await read(repoDir, "go.mod")).match(/^toolchain\s+go(\d+\.\d+\.\d+)\s*$/m)?.[1];
const releaseLine = releaseManifest.split(/\r?\n/).find((line) => line.trim() && !line.trimStart().startsWith("#"));
const [releaseVersion, releaseName] = releaseLine?.split("|").map((value) => value.trim()) ?? [];
assert(releaseVersion && releaseName, "release manifest has no current version and name");
const releaseLabel = `v${releaseVersion} · ${releaseName}`;
const releaseUrl = `https://github.com/shreyam1008/dbterm/releases/tag/v${releaseVersion}`;
const sitePackage = JSON.parse(await read(siteDir, "package.json"));
assert(sitePackage.version === releaseVersion, "site/package.json version differs from the release manifest");

const sitemap = await readDist("sitemap.xml");
const sitemapUrls = [...sitemap.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]);
const expectedUrls = routes.map(expectedUrl);
// Node returns platform separators for recursive directory entries. Keep the
// verifier's route contract URL-shaped so it behaves identically on Windows
// and POSIX CI hosts.
const generatedPaths = (await readdir(distDir, { recursive: true }))
  .map((relativePath) => relativePath.split(path.sep).join("/"));
const generatedFiles = new Set(generatedPaths);
const generatedRoutes = generatedPaths
  .filter((relativePath) => relativePath === "index.html" || relativePath.endsWith("/index.html"))
  .map((relativePath) => (relativePath === "index.html" ? "" : relativePath.slice(0, -"index.html".length)))
  .sort();
assert(
  generatedRoutes.length === routes.length &&
    generatedRoutes.every((route) => routes.includes(route)) &&
    routes.every((route) => generatedRoutes.includes(route)),
  `generated HTML routes differ from the documented public route set:\n${generatedRoutes.join("\n")}`
);
assert(sitemapUrls.length === routes.length, `sitemap must contain exactly ${routes.length} URLs`);
assert(new Set(sitemapUrls).size === sitemapUrls.length, "sitemap contains a duplicate URL");
assert(
  expectedUrls.every((url) => sitemapUrls.includes(url)) && sitemapUrls.every((url) => expectedUrls.includes(url)),
  `sitemap routes differ from the public route set:\n${sitemapUrls.join("\n")}`
);

const manifest = JSON.parse(await read(repoDir, "docs/screenshots.json"));
const readme = (await read(repoDir, "README.md")).replace(/\r\n/g, "\n");
assert(readme.includes(`<!-- tour:start -->\n${renderTour(manifest)}\n<!-- tour:end -->`),
  "README screenshot tour is stale; run bun run scripts/readme-tour.mjs from site/");
const screens = new Map();
const altTexts = new Set();
const sectionIds = new Set(manifest.sections.map((s) => s.id));
assert(sectionIds.size === manifest.sections.length && sectionIds.size > 0, "invalid tour chapters");
assert(sitemap.includes('xmlns:image="http://www.google.com/schemas/sitemap-image/1.1"'), "missing image sitemap namespace");
const imageBytes = new Map();
async function checkPNG(source, { width, height }) {
  const asset = source.slice("site/public/".length);
  const data = await readFile(path.join(distDir, asset));
  assert(data.subarray(0, 8).toString("hex") === "89504e470d0a1a0a" &&
    data.readUInt32BE(16) === width && data.readUInt32BE(20) === height, `wrong PNG dimensions: ${asset}`);
  const url = expectedUrl(asset);
  imageBytes.set(url, data);
  return url;
}
const card = manifest.socialPreview;
const cardUrl = await checkPNG(card.path, card);
assert(card.width === 1280 && card.height === 640 && card.alt.trim() && imageBytes.get(cardUrl).length < 1_000_000,
  "social preview must be a 1280×640 PNG under 1 MB with descriptive alt text");
for (const screen of manifest.screenshots) {
  assert(sectionIds.has(screen.section) && /^site\/public\/screenshots\/[a-z0-9-]+\.png$/.test(screen.path), `invalid screenshot: ${screen.path}`);
  const url = await checkPNG(screen.path, manifest);
  const webp = await readFile(path.join(distDir, screen.path.slice("site/public/".length).replace(/\.png$/, ".webp")));
  imageBytes.set(url.replace(/\.png$/, ".webp"), webp);
  const rgba = (input) => sharp(input).ensureAlpha().raw().toBuffer();
  assert(webp.length < imageBytes.get(url).length && (await rgba(webp)).equals(await rgba(imageBytes.get(url))),
    `WebP must be smaller and pixel-identical: ${screen.path}`);
  assert(!screens.has(url) && !altTexts.has(screen.alt) && screen.alt.trim() && screen.workflow.trim(), `missing or duplicate image metadata: ${screen.path}`);
  screens.set(url, screen);
  altTexts.add(screen.alt);
}
const imageSitemap = new Map([...sitemap.matchAll(/<url>\s*<loc>([^<]+)<\/loc>([\s\S]*?)<\/url>/g)].map(([, url, body]) =>
  [url, [...body.matchAll(/<image:loc>([^<]+)<\/image:loc>/g)].map((m) => m[1])]));
const plain = (text) => text?.replaceAll("&amp;", "&").replaceAll("&#39;", "'").replaceAll("&quot;", '"');
const blocksIndexing = (value) => /\b(?:noindex|noimageindex|none)\b/i.test(value);
function checkPage(route, html) {
  const label = route || "/";
  const title = html.match(/<title>([\s\S]*?)<\/title>/i)?.[1].trim();
  const descriptionValues = metaContent(html, "description");
  const canonicals = linksByRel(html, "canonical");
  const robots = metaContent(html, "robots").join(",").toLowerCase();

  assert(title, `${label} has no non-empty title`);
  assert(descriptionValues.length === 1 && descriptionValues[0].trim(), `${label} needs one description`);
  assert((html.match(/<h1(?:\s|>)/gi) ?? []).length === 1, `${label} needs exactly one h1`);
  assert(canonicals.length === 1 && canonicals[0].href === expectedUrl(route), `${label} canonical is not self-referencing`);
  assert(!blocksIndexing(robots) && robots.includes("max-image-preview:large"), `${label} restricts page or image indexing`);
  const og = (property) => attribute(tags(html, "meta").find((tag) => attribute(tag, "property") === `og:${property}`) ?? "", "content");
  assert(og("url") === expectedUrl(route), `${label} Open Graph URL differs from the canonical`);
  if (route === "") assert(og("image") === cardUrl, "home must share the dbterm preview card");
  const social = route === "" ? card : screens.get(og("image"));
  const dimensions = route === "" ? card : manifest;
  assert(social && og("image:type") === "image/png" &&
    +og("image:width") === dimensions.width && +og("image:height") === dimensions.height && plain(og("image:alt")) === social.alt &&
    metaContent(html, "twitter:image")[0] === og("image") &&
    plain(metaContent(html, "twitter:image:alt")[0]) === social.alt, `${label} has incorrect social image metadata`);
  const visible = new Set();
  for (const tag of tags(html, "img")) {
    const src = attribute(tag, "src");
    assert(src, `${label} has an image without an HTML src`);
    const url = new URL(src, expectedUrl(route));
    if (url.origin === siteRoot.origin) assert(generatedFiles.has(outputPath(url)), `${label} references missing image: ${src}`);
    const image = screens.get(url.href);
    if (!image) continue;
    assert(plain(attribute(tag, "alt")) === image.alt && +attribute(tag, "width") === manifest.width &&
      +attribute(tag, "height") === manifest.height, `${label} wrong image alt or size: ${src}`);
    visible.add(url.href);
  }
  const listed = imageSitemap.get(expectedUrl(route));
  assert(listed && listed.length === visible.size && new Set(listed).size === visible.size &&
    listed.every((url) => visible.has(url)), `${label} HTML and image sitemap differ`);
  if (route === "" || route === "features/") {
    for (const url of visible) {
      const webp = new URL(url).pathname.replace(/\.png$/, ".webp");
      assert(html.includes(`srcset="${webp}"`), `${label} missing lossless source: ${webp}`);
    }
    assert(visible.size === screens.size, `${label} needs all ${screens.size} screenshots`);
    for (const id of sectionIds) assert(html.includes(`id="tour-${id}"`), `${label} missing chapter: ${id}`);
  }
  if (route === "backup/") {
    for (const id of ["backup", "compare-backups", "reports", "recovery"]) {
      assert(sectionIds.has(id) && html.includes(`id="tour-${id}"`), `backup missing chapter: ${id}`);
      for (const [url, screen] of screens) {
        if (screen.section === id) assert(visible.has(url), `backup missing screenshot: ${url}`);
      }
    }
  }
  const schemaImages = new Set();
  let video;
  for (const [, json] of html.matchAll(/<script\b[^>]*type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/g)) {
    JSON.parse(json, (_, obj) => {
      if (obj?.["@type"] === "ImageObject" && obj.contentUrl) schemaImages.add(obj.contentUrl);
      if (obj?.["@type"] === "VideoObject") video = obj;
      return obj;
    });
  }
  for (const url of visible) assert(schemaImages.has(url), `${label} missing structured screenshot: ${url}`);
  if (route === "first-workflow/") {
    const mediaUrl = (tag, attr) => {
      const src = attribute(tags(html, tag)[0] ?? "", attr);
      const url = new URL(src, expectedUrl(route));
      assert(src && url.origin === siteRoot.origin && generatedFiles.has(outputPath(url)), `missing workflow ${tag} ${attr}`);
      return url.href;
    };
    assert(video?.name && video.description && video.duration && Number.isFinite(Date.parse(video.uploadDate)) &&
      video.thumbnailUrl === mediaUrl("video", "poster") && video.contentUrl === mediaUrl("source", "src"),
      "workflow video metadata must describe the embedded recording");
    mediaUrl("track", "src");
    return { title, description: descriptionValues[0], image: og("image"), video };
  }
  return { title, description: descriptionValues[0], image: og("image") };
}

const localPages = new Map();
const titles = new Set();
const descriptions = new Set();
for (const route of routes) {
  const page = checkPage(route, await readDist(htmlPath(route)));
  assert(!titles.has(page.title), `${route} duplicates another page title`);
  assert(!descriptions.has(page.description), `${route} duplicates another page description`);
  titles.add(page.title);
  descriptions.add(page.description);
  localPages.set(route, page);
}

const notFound = await readDist("404.html");
assert(metaContent(notFound, "robots").some((value) => /(?:^|,)\s*noindex(?:,|$)/i.test(value)), "404 must be noindex");
assert(linksByRel(notFound, "canonical").length === 0, "404 must not publish a canonical URL");

const htmlDocuments = routes.map((route) => ({ path: htmlPath(route), url: expectedUrl(route) }));
htmlDocuments.push({ path: "404.html", url: expectedUrl("404.html") });
for (const page of htmlDocuments) {
  const html = await readDist(page.path);
  for (const anchor of tags(html, "a")) {
    const href = attribute(anchor, "href");
    if (!href) continue;
    const targetUrl = new URL(href, page.url);
    if (targetUrl.origin !== siteRoot.origin) continue;
    const targetPath = outputPath(targetUrl);
    assert(generatedFiles.has(targetPath), `${page.path} links to missing output: ${href}`);
    if (!targetUrl.hash || !targetPath.endsWith(".html")) continue;
    const fragment = decodeURIComponent(targetUrl.hash.slice(1));
    const targetHtml = await readDist(targetPath);
    const targets = new Set(
      [...targetHtml.matchAll(/\b(?:id|name)=["']([^"']+)["']/gi)].map((match) => match[1])
    );
    assert(targets.has(fragment), `${page.path} links to missing fragment: ${href}`);
  }
}

const guideHtml = await readDist("guide/index.html");
for (const marker of [
  "Create and manage connections",
  "Read-Only Guard",
  "not a database security boundary",
  "Work with result rows and columns",
  "Back up and restore databases",
  "Required tools and agent PATH",
  "Connect trusted AI agents through MCP",
  "Troubleshooting"
]) {
  assert(guideHtml.includes(marker), `guide HTML is missing: ${marker}`);
}
const guideAlternates = linksByRel(guideHtml, "alternate");
assert(
  guideAlternates.some((link) => link.type === "text/markdown" && link.href === expectedUrl("guide.md")),
  "guide must link its Markdown alternate"
);
assert(
  linksByRel(guideHtml, "describedby").some(
    (link) => link.href && new URL(link.href, expectedUrl("guide/")).href === expectedUrl("llms.txt")
  ),
  "guide must link the agent-readable documentation index"
);

const documentMarkers = new Map([
  ["guide.md", ["# dbterm complete user guide", "## Create and manage connections", "## Troubleshooting"]],
  ["backup.md", ["# dbterm Backup Center", "## Inspect and restore"]],
  ["comparison.md", ["# Choosing a terminal database explorer", "## Workflow comparison", "## Measurements"]],
  ["agents.md", ["# dbterm MCP server", "## SQL safety"]],
  ["change-profiler.md", ["# Change Profiler checkpoints", "## Incremental journal", "## Snapshot comparison"]],
  ["readme.md", ["# dbterm", "## CLI reference"]],
  ["security.md", ["# Security policy"]],
  ["llms-full.txt", [
    "# dbterm — complete product and operating documentation",
    "# Complete user guide",
    "# dbterm Backup Center",
    "# dbterm MCP server",
    "# Change Profiler checkpoints",
    "# Security policy",
    "# Release manifest"
  ]],
  ["product.json", [
    "\"slug\": \"dbterm\"",
    "\"canonicalUrl\": \"https://dbterm.shreyam1008.com.np/\"",
    "\"documentation\"",
    "\"agentDiscovery\""
  ]]
]);
for (const [relativePath, markers] of documentMarkers) {
  const contents = await readDist(relativePath);
  assert(contents.trim(), `${relativePath} is empty`);
  for (const marker of markers) assert(contents.includes(marker), `${relativePath} is missing: ${marker}`);
}

const indexHtml = await readDist("index.html");
const webmcp = [...indexHtml.matchAll(/<script\b[^>]*>([\s\S]*?)<\/script>/g)]
  .map((match) => match[1]).find((script) => script.includes("get_dbterm_release"));
assert(webmcp, "missing WebMCP script");
const tools = new Map();
runInNewContext(webmcp, {
  window: { location: siteRoot, addEventListener() {} },
  document: { modelContext: { registerTool(tool) { tools.set(tool.name, tool); } } },
  navigator: {}, AbortController,
});
const release = tools.get("get_dbterm_release")?.execute({});
assert(release?.version === releaseVersion && release.url === releaseUrl, "WebMCP release differs from the release manifest");
assert(tools.has("open_dbterm_resource"), "WebMCP public resource lookup missing");
assert(indexHtml.includes('href="https://apps.microsoft.com/detail/9P0RG2ZJ47M8"'), "home must link the live dbterm Microsoft Store listing");
assert(!indexHtml.includes("Microsoft Store is not published yet"), "home still claims the Microsoft Store listing is unpublished");
assert(indexHtml.includes(`"softwareVersion":"${releaseVersion}"`), "home structured data version differs from the release manifest");
assert(releaseGo && indexHtml.includes(`Go ${releaseGo}`), "home must identify the pinned Go release toolchain");
assert(indexHtml.includes("dbterm query --sqlite") && guideHtml.includes('id="run-a-read-only-query-from-the-shell"'),
  "home and guide must show the read-only CLI");
assert(indexHtml.includes(releaseUrl), "home release URL differs from the release manifest");
assert(indexHtml.split(releaseLabel).length - 1 >= 3, "home release labels differ from the release manifest");
assert(indexHtml.includes('href="/guide/#browse-a-database"'), "home must link the keyboard browsing guide");
assert(guideHtml.includes(`"softwareVersion":"${releaseVersion}"`), "guide structured data version differs from the release manifest");
assert(guideHtml.includes(`Source manual · Latest release: dbterm ${releaseLabel}`) &&
  guideHtml.includes(`href="https://github.com/shreyam1008/dbterm/blob/v${releaseVersion}/docs/user-guide.md"`),
  "guide visible release or manual link differs from the release manifest");
const fullDocumentation = await readDist("llms-full.txt");
assert(
  fullDocumentation.includes(`Canonical full-text context for dbterm v${releaseVersion} “${releaseName}”`),
  "llms-full release differs from the release manifest"
);

for (const relativePath of ["readme.md", "llms-full.txt"]) {
  const contents = await readDist(relativePath);
  assert(!/\]\((?:LICENSE|docs\/|packaging\/|site\/public\/)/.test(contents), `${relativePath} retains a repository-relative README link`);
  for (const url of screens.keys()) assert(contents.includes(`](${url})`), `${relativePath} missing ${url}`);
  for (const match of contents.matchAll(/\]\(([^)\s]+)\)/g)) {
    const targetUrl = new URL(match[1], expectedUrl(relativePath));
    if (targetUrl.origin !== siteRoot.origin) continue;
    assert(generatedFiles.has(outputPath(targetUrl)), `${relativePath} links to missing output: ${match[1]}`);
  }
}

const llms = await readDist("llms.txt");
const llmsListLines = llms.split(/\r?\n/).filter((line) => line.startsWith("- "));
assert(llmsListLines.length > 0, "llms.txt has no documentation links");
assert(
  llmsListLines.every((line) => /^- \[[^\]]+\]\((https?:\/\/[^)]+)\):\s+\S/.test(line)),
  "every llms.txt list item must use '- [label](URL): description' syntax"
);
assert(!/^- [^\[][^\n]*:\s*https?:\/\//m.test(llms), "llms.txt contains a bare-URL list item");

const llmsLinks = [...llms.matchAll(/\[[^\]]+\]\((https?:\/\/[^)]+)\)/g)].map((match) => new URL(match[1]));
for (const url of llmsLinks.filter((url) => url.origin === siteRoot.origin)) {
  const contents = await readDist(outputPath(url));
  assert(contents.trim(), `local llms.txt URL has no generated output: ${url.href}`);
}

const generatedProduct = await readDist("product.json");
assert(generatedProduct.trimEnd() === productSource.trimEnd(), "dist/product.json differs from repository product.json");
const product = JSON.parse(generatedProduct);
const packages = indexHtml.match(/<div id="package-versions"[^>]*>([\s\S]*?)<\/div>/)?.[1];
assert(packages && llms.includes(`${siteRoot.href}#package-versions`), "package comparison must be discoverable");
for (const channel of ["APT repository", "Homebrew tap", "Scoop bucket", "WinGet", "Microsoft Store listing"]) {
  const item = product.distributions.find((entry) => entry.channel === channel);
  assert(item?.status === "live" && item.version && /^\d{4}-\d{2}-\d{2}$/.test(item.verifiedAt), `${channel} needs a verified version`);
  const href = channel === "APT repository" ? "/guide/#signed-apt" : item.url;
  const [caption, list] = packages.split("<ul");
  const row = list.split("</li>").find((line) => line.includes(`href="${href}"`));
  const label = row?.match(/<a\b[^>]*>([^<]*)<\/a>/)?.[1].trim();
  assert(label?.endsWith(` ${item.version}`) && (caption + row).includes(`datetime="${item.verifiedAt}"`), `${channel} version or date differs from product.json`);
}
for (const channel of ["Product website", "GitHub Releases"]) {
  const distribution = product.distributions?.find((entry) => entry.channel === channel);
  assert(distribution?.version === releaseVersion, `${channel} version differs from the release manifest`);
}
assert(
  product.distributions?.find((entry) => entry.channel === "GitHub Releases")?.url === releaseUrl,
  "GitHub Releases URL differs from the release manifest"
);
for (const [route, version] of [
  [".well-known/status.json", (document) => document.version],
  [".well-known/mcp/server-card.json", (document) => document.serverInfo.version],
  ["openapi.json", (document) => document.info.version],
]) {
  assert(version(JSON.parse(await readDist(route))) === releaseVersion, `${route} version differs from the release manifest`);
}

const localSkill = await read(repoDir, ".agents/skills/use-dbterm/SKILL.md");
const publicSkill = await read(siteDir, "public/.well-known/agent-skills/use-dbterm/SKILL.md");
const generatedSkill = await readDist(".well-known/agent-skills/use-dbterm/SKILL.md");
assert(localSkill === publicSkill && localSkill === generatedSkill, "Agent Skill copies have drifted");
// Git may materialize text with CRLF on Windows. Discovery digests are based
// on the repository's canonical LF representation so one index works on every
// supported build host.
const canonicalSkill = localSkill.replace(/\r\n/g, "\n");
const skillDigest = `sha256:${createHash("sha256").update(canonicalSkill).digest("hex")}`;
const publicIndex = await read(siteDir, "public/.well-known/agent-skills/index.json");
const generatedIndex = await readDist(".well-known/agent-skills/index.json");
assert(publicIndex === generatedIndex, "generated Agent Skill index differs from its public source");
const indexedSkill = JSON.parse(generatedIndex).skills?.find((skill) => skill.name === "use-dbterm");
assert(indexedSkill?.digest === skillDigest, "Agent Skill discovery digest does not match SKILL.md");

const robotsText = await readDist("robots.txt");
const { default: reader } = await import("../dist/_worker.js");
const search = (q, method = "GET") => reader.fetch(new Request(expectedUrl(`.well-known/search?q=${q}`), { method }), {
  ASSETS: { async fetch(req) {
    assert(req.url === expectedUrl("llms.txt"), "search must use the local directory only");
    return new Response(await readDist("llms.txt"));
  } }
});
assert(JSON.stringify(JSON.parse(await readDist("_routes.json")).include) === '["/.well-known/search"]', "keep APT and site assets static");
assert((await readDist("product.md")).includes("endpoint: \"" + expectedUrl(".well-known/search?q={query}")), "Markdown search link missing");
assert((await readDist("index.html")).includes('name="agent:endpoint"'), "HTML search link missing");
assert((await (await search("PostgreSQL+backup")).text()).includes("/backup.md"), "backup search failed");
assert((await (await search("about")).text()).startsWith("# Search results\n\n- ["), "product search failed");
assert((await search("sql", "POST")).status === 405, "search must be read-only");
assert((await search("sql", "HEAD")).body === null, "HEAD must be empty");
assert((await search("x".repeat(129))).status === 400, "reject overlong queries");
assert(/^User-agent:\s*\*$/im.test(robotsText), "robots.txt needs the wildcard user agent");
assert(/^Allow:\s*\/$/im.test(robotsText), "robots.txt must allow crawling");
assert(/^Disallow:\s*\/cdn-cgi\/$/im.test(robotsText), "robots.txt must exclude Cloudflare-managed endpoints");
assert(new RegExp(`^Sitemap:\\s*${expectedUrl("sitemap.xml").replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`, "im").test(robotsText), "robots.txt sitemap URL is wrong");
const contentSignal = robotsText.match(/^Content-Signal:\s*(.+)$/im)?.[1] ?? "";
for (const signal of ["search=yes", "ai-input=yes", "ai-train=yes", "use=full"]) {
  assert(contentSignal.split(/\s*,\s*/).includes(signal), `robots.txt Content-Signal is missing ${signal}`);
}

console.log(`Discovery verification passed: ${routes.length} indexable pages, ${screens.size} screenshots, ${documentMarkers.size} generated documents, Agent Skill ${skillDigest}.`);

// Opt in after the production deployment has finished. Compare the public
// page contract, not whole HTML files: the edge can legitimately inject scripts.
if (process.argv.includes("--live")) {
  const { verifyLive } = await import("./verify-live.mjs");
  await verifyLive({ siteRoot, readDist, localPages, checkPage, imageBytes, blocksIndexing });
}
