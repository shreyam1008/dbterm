import type { APIRoute } from "astro";
import { currentRelease } from "../../lib/release";
import status from "../../lib/status.json";

export const prerender = true;
export const GET: APIRoute = () => Response.json({ ...status, version: currentRelease.version });
