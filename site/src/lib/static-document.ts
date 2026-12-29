export const staticDocument = (body: string, contentType: string) =>
  new Response(body.endsWith("\n") ? body : `${body}\n`, {
    headers: {
      "Content-Type": `${contentType}; charset=utf-8`,
      "Access-Control-Allow-Origin": "*"
    }
  });

const readmeLinkTargets = new Map([
  ["go.mod", "https://github.com/shreyam1008/dbterm/blob/main/go.mod"],
  ["docs/apt-signing.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/apt-signing.md"],
  ["docs/reviews/read-only-workbench.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/read-only-workbench.md"],
  ["docs/reviews/performance-history.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/performance-history.md"],
  ["docs/reviews/sqlite-playground.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/sqlite-playground.md"],
  ["docs/reviews/terminal-explorer.md", "https://dbterm.shreyam1008.com.np/comparison.md"],
  ["docs/reviews/terminal-explorer.md#measurements", "https://github.com/shreyam1008/dbterm/blob/main/docs/reviews/terminal-explorer.md#measurements"],
  [
    "docs/reviews/assets/workbench-after-120x34.png",
    "https://raw.githubusercontent.com/shreyam1008/dbterm/main/docs/reviews/assets/workbench-after-120x34.png"
  ],
  ["packaging/PACKAGING.md", "https://github.com/shreyam1008/dbterm/blob/main/packaging/PACKAGING.md"],
  ["docs/microsoft-store.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/microsoft-store.md"],
  ["LICENSE", "https://github.com/shreyam1008/dbterm/blob/main/LICENSE"],
  ["docs/user-guide.md", "https://dbterm.shreyam1008.com.np/guide.md"],
  ["docs/user-guide.md#run-a-read-only-query-from-the-shell", "https://dbterm.shreyam1008.com.np/guide/#run-a-read-only-query-from-the-shell"],
  ["docs/first-workflow.md", "https://dbterm.shreyam1008.com.np/first-workflow/"],
  ["docs/backup.md", "https://dbterm.shreyam1008.com.np/backup.md"],
  ["docs/backup.md#turso-and-cloudflare-d1-recovery-drill", "https://dbterm.shreyam1008.com.np/backup/#tour-recovery"],
  ["docs/change-profiler.md", "https://dbterm.shreyam1008.com.np/change-profiler.md"],
  ["docs/marketing-plan.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/marketing-plan.md"],
  ["docs/distribution-log.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/distribution-log.md"],
  ["docs/domain-release.md", "https://github.com/shreyam1008/dbterm/blob/main/docs/domain-release.md"],
  [
    "docs/project-reference.md#file-map",
    "https://github.com/shreyam1008/dbterm/blob/main/docs/project-reference.md#file-map"
  ]
]);

export const rewriteReadmeLinksForSite = (body: string) =>
  body.replace(/\]\(([^)\s]+)\)/g, (link, target: string) => {
    if (target.startsWith("site/public/screenshots/")) {
      return `](https://dbterm.shreyam1008.com.np/${target.slice("site/public/".length)})`;
    }
    const publicTarget = readmeLinkTargets.get(target);
    return publicTarget ? `](${publicTarget})` : link;
  });
