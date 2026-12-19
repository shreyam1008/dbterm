import releaseManifest from "../../../cmd/dbterm/releases.txt?raw";
import goModule from "../../../go.mod?raw";

const pinnedGo = goModule.match(/^toolchain\s+go(\d+\.\d+\.\d+)\s*$/m)?.[1];
if (!pinnedGo) throw new Error("go.mod has no pinned release toolchain");
export const releaseGo = pinnedGo;

const releaseLine = releaseManifest
  .split(/\r?\n/)
  .find((line) => line.trim() && !line.trimStart().startsWith("#"));
const [version, name] = releaseLine?.split("|").map((value) => value.trim()) ?? [];

if (!version || !name) throw new Error("cmd/dbterm/releases.txt has no valid current release");

export const currentRelease = {
  version,
  name,
  label: `v${version} · ${name}`,
  url: `https://github.com/shreyam1008/dbterm/releases/tag/v${version}`
};
