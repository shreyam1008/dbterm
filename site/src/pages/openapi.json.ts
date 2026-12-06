import type { APIRoute } from "astro";
import openapi from "../lib/openapi.json";
import { currentRelease } from "../lib/release";

export const prerender = true;
export const GET: APIRoute = () => Response.json({
  ...openapi,
  info: { ...openapi.info, version: currentRelease.version },
});
