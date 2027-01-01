// Only search the published directory. The database client, local MCP server
// and browser SQLite demo never participate in these reads.
export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (url.pathname !== "/.well-known/search") return env.ASSETS.fetch(request);
    const headers = {
      "Content-Type": "text/markdown; charset=utf-8",
      "X-Robots-Tag": "noindex",
      "Cache-Control": "no-store",
      "Access-Control-Allow-Origin": "*",
      Allow: "GET, HEAD, OPTIONS"
    };
    const send = (body, status = 200) =>
      new Response(request.method === "HEAD" ? null : body, { status, headers });
    if (request.method === "OPTIONS") return send(null, 204);
    if (!["GET", "HEAD"].includes(request.method)) return send("Use GET or HEAD.", 405);
    const queries = url.searchParams.getAll("q");
    const help = "# dbterm documentation search\n\nUse ?q=backup with 2–128 characters.\n";
    if (!queries.length) return send(help);
    if (queries.length !== 1 || queries[0].length > 128 || queries[0].trim().length < 2) return send(help, 400);
    const words = queries[0].trim().toLowerCase().split(/\s+/);
    const directory = await env.ASSETS.fetch(new Request(new URL("/llms.txt", url)));
    if (!directory.ok) return send("Directory unavailable.", 503);
    const lines = (await directory.text()).split("\n").filter(line => {
      const match = /^- \[(.+?)\]\(https:\/\/dbterm\.shreyam1008\.com\.np\/[^)]*\)(.*)$/.exec(line);
      if (!match) return false;
      const text = `dbterm ${match[1]} ${match[2]}`.toLowerCase();
      return words.every(word => text.includes(word));
    });
    return send(`# Search results\n\n${lines.slice(0, 10).join("\n") || "No matching guides."}\n`);
  }
};
