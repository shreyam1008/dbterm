import type { APIRoute } from "astro";
import { currentRelease } from "../../../lib/release";
import card from "../../../lib/mcp-server-card.json";

export const prerender = true;
export const GET: APIRoute = () => Response.json({
  ...card,
  serverInfo: { ...card.serverInfo, version: currentRelease.version },
});
