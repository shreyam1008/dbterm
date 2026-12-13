import { readFile, writeFile } from "node:fs/promises";

// Keep GitHub's static, no-JavaScript tour and the Astro walkthrough in sync.
export function renderTour({ sections, screenshots }) {
  return sections.map((section) => {
    const screens = screenshots.filter((s) => s.section === section.id);
    if (screens.length !== 2) throw new Error(`expected a pair of screenshots for ${section.id}`);
    const row = (cell) => `| ${screens.map(cell).join(" | ")} |`;
    return [
      `### ${section.title}${section.preview ? " (Preview)" : ""}`,
      "",
      `\`${section.keys}\` — ${section.body}`,
      "",
      row((s) => s.workflow),
      row(() => "---"),
      row((s) => `[![${s.alt}](${s.path})](${s.path})`)
    ].join("\n");
  }).join("\n\n");
}

if (import.meta.main) {
  const path = new URL("../../README.md", import.meta.url);
  const manifest = JSON.parse(await readFile(new URL("../../docs/screenshots.json", import.meta.url), "utf8"));
  const body = await readFile(path, "utf8");
  const section = /<!-- tour:start -->[\s\S]*?<!-- tour:end -->/;
  if (!section.test(body)) throw new Error("README tour markers missing");
  await writeFile(path, body.replace(section, () => `<!-- tour:start -->\n${renderTour(manifest)}\n<!-- tour:end -->`));
}
