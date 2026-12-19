import type { APIRoute } from "astro";
import { publicDir } from "astro:config/server";
import { fileURLToPath } from "node:url";
import sharp from "sharp";
import captures from "../../../../docs/screenshots.json";

// Keep the PNGs as the single source for GitHub, search engines and full-size
// links. Generate the lighter, pixel-identical browser variants at build time.
export function getStaticPaths() {
  return captures.screenshots.map(({ path }) => ({
    params: { name: path.split("/").pop()!.replace(/\.png$/, "") }
  }));
}

export const GET: APIRoute = async ({ params }) => {
  const png = fileURLToPath(new URL(`screenshots/${params.name}.png`, publicDir));
  const bytes = await sharp(png).webp({ lossless: true }).toBuffer();
  return new Response(new Uint8Array(bytes), { headers: { "Content-Type": "image/webp" } });
};
