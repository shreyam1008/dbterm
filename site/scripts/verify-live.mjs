import assert from "node:assert/strict";

// Fetch only URLs from the verified local build. A redirect, preview host,
// bot challenge or stale deployment must not count as a public release.
export async function verifyLive({ siteRoot, readDist, localPages, checkPage, imageBytes, blocksIndexing }) {
  async function get(route, type) {
    const url = new URL(route, siteRoot);
    assert.equal(url.origin, siteRoot.origin);
    const response = await fetch(url, {
      headers: { Accept: type },
      redirect: "manual",
      signal: AbortSignal.timeout(15_000)
    });
    assert.equal(response.status, 200, `${url}: HTTP ${response.status}`);
    const mime = response.headers.get("content-type")?.split(";")[0].trim().toLowerCase();
    assert.equal(mime, type, `${url}: expected ${type}, got ${mime}`);
    const robots = response.headers.get("x-robots-tag") ?? "";
    assert(!blocksIndexing(robots), `${url}: X-Robots-Tag: ${robots}`);
    return response;
  }

  const lf = (s) => s.replaceAll("\r\n", "\n");
  const search = await fetch(new URL(".well-known/search?q=backup", siteRoot), {
    headers: { Accept: "text/markdown" }, redirect: "manual", signal: AbortSignal.timeout(15_000)
  });
  assert.equal(search.status, 200);
  assert.match(search.headers.get("content-type") || "", /^text\/markdown/);
  assert.match(search.headers.get("x-robots-tag") || "", /noindex/);
  assert.match(await search.text(), /^# Search results\n[^]*\/backup\.md/);
  for (const [route, type, source = route] of [
    ["sitemap.xml", "application/xml"],
    ["robots.txt", "text/plain"],
    ["product.json", "application/json"],
    ["product.md", "text/markdown"],
    ["", "text/markdown", "product.md"],
    ["comparison.md", "text/markdown"]
  ]) {
    const response = await get(route, type);
    assert(lf(await response.text()) === lf(await readDist(source)),
      `${response.url} (${type}) differs from dist/${source}; check the published commit and edge cache`);
  }

  for (const [route, expected] of localPages) {
    const response = await get(route, "text/html");
    const actual = checkPage(route, await response.text());
    assert.deepEqual(actual, expected, `${response.url}: stale page metadata`);
  }

  const images = [...imageBytes];
  for (let i = 0; i < images.length; i += 4) {
    await Promise.all(images.slice(i, i + 4).map(async ([url, expected]) => {
      const response = await get(url, url.endsWith(".webp") ? "image/webp" : "image/png");
      assert(expected.equals(Buffer.from(await response.arrayBuffer())), `${url}: published image differs from dist`);
    }));
  }
  console.log(`Verified ${siteRoot}: ${localPages.size} HTML pages, ${images.length} images, sitemap, crawler policy, product metadata and Markdown.`);
}
