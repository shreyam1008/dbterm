import type { APIRoute } from "astro";
import comparison from "../../../docs/reviews/terminal-explorer.md?raw";
import { staticDocument } from "../lib/static-document";

export const prerender = true;
export const GET: APIRoute = () => staticDocument(comparison, "text/markdown");
