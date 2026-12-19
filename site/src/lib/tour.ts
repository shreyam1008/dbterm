import captures from "../../../docs/screenshots.json";

const base = import.meta.env.BASE_URL.replace(/\/$/, "");
const publicPath = (path: string) => base + path.replace(/^site\/public/, "");
export const { width, height } = captures;
export const socialPreview = { ...captures.socialPreview, src: publicPath(captures.socialPreview.path) };
export const tour = captures.sections.map((section) => ({
  ...section,
  screens: captures.screenshots
    .filter((screen) => screen.section === section.id)
    .map((screen) => ({
      ...screen, src: publicPath(screen.path), webp: publicPath(screen.path).replace(/\.png$/, ".webp"), width, height
    }))
}));

export const explorer = tour.find((s) => s.id === "browse")!.screens[0];
export const backupSections = ["backup", "compare-backups", "reports", "recovery"];
export const backupScreens = tour.filter((s) => backupSections.includes(s.id));
export const screensForRoute = (route: string) =>
  (route === "backup/" ? backupScreens : ["", "features/"].includes(route) ? tour : []).flatMap((s) => s.screens);

export const imageObjects = (site: URL | undefined, route: string) =>
  screensForRoute(route).map((screen) => ({
    "@type": "ImageObject",
    name: screen.alt,
    caption: screen.workflow,
    contentUrl: new URL(screen.src, site).href,
    width,
    height,
    encodingFormat: "image/png"
  }));
