# Homepage background performance

Updated 19 December 2026 · Sunkoshi and earlier measurements

## Smaller screenshots in Sunkoshi

The build encodes all 36 terminal PNGs as lossless WebP and verifies their decoded RGBA pixels against the originals. Combined size: **2,532,888 → 820,644 bytes**. The hero alone went from 157,406 to 39,940 bytes. `<picture>` lets the browser choose a format in the page and lightbox. The full-size links, GitHub README and image sitemap still point to PNGs.

Compared the deployed `3ada11e` build and the candidate locally in Chrome 159 on Linux at 390×844, 1440×900 and 1920×1200. Before interaction, with reduced motion, decoded subresources at network idle fell from **349,001 to 231,535 bytes** at each size (−33.7%, excludes HTML). Only the hero screenshot loaded. No SQLite module or WASM request, horizontal overflow or gallery navigation error. With JavaScript disabled the 36 links still opened PNGs. A separate motion-enabled check found zero shader clock advances under the navigation during the relationship journey and confirmed playback resumed on return.

## Earlier background work

With the optimized background, the homepage used **54% less Chrome CPU time and 52% less GPU render time** in a local Intel graphics test. The WebGL2 noise field keeps the same shader, colors, pattern placement, CSS gradients and motion speed while drawing fewer frames.

The live site's original shader script matched the local baseline (`bbf262a`, SHA-256 `830c054c85c1490cd6c6da38aa3392d7130417c0566bb40bda5d5aaa42aff36f`). To isolate the effect, alternate between that script and the preview script on **the same locally built preview page**. Confirm that neither run fetches the SQLite demo during the stationary sample. The page-load and scrolling checks below compare the two complete local builds instead.

## What changed

- Load the renderer on first interaction or after five seconds, only when the background is in view and the page is visible. The old code delayed initialization but still downloaded the renderer immediately. The effect's entry script fell from 21,351 to 1,660 bytes (6,779 to 868 bytes with gzip level 9). An eligible visit also fetches 20,946 bytes later (6,670 gzip). A 1,342-byte preload helper is shared with the demo. Splitting the code reduces initial transfer, not total transfer for a visit that activates the effect.
- Skip that download on narrow or coarse-pointer screens, with reduced motion, higher contrast, forced colors, Save-Data or low hardware hints. Respect changes while the page is open. Keep the CSS fallback if the module or WebGL fails.
- Use a 240,000-pixel target instead of 480,000. Check a rolling 50 ms deadline on each animation frame, targeting 20 draws/s independently of the display refresh rate. Advance the shader clock by 0.12 × elapsed milliseconds, counting at most 100 ms after a stall and skipping missed deadlines. Pause when hidden or out of view. Only the background has this limit.
- Ask WebGL to avoid major performance caveats. Some browsers still grant software contexts. When a known software renderer is identifiable locally, draw the pattern once and refresh it on theme or size changes. No renderer information is sent anywhere.

## Measurements

Chrome 159.0.8154.58, Linux, 1440×900 at DPR 1, Intel integrated graphics (ARL), ANGLE OpenGL ES 3.2 / Mesa 26.2.4. Medians of three 3.5-second samples per script in alternating order after activation and 850 ms warmup. CPU is the sum of Chrome process CPU seconds from `SystemInfo.getProcessInfo` divided by wall time; it can exceed one core. GPU is the Chrome GPU process's Linux `drm-engine-render` counter delta, counting each `drm-client-id` once. Both include compositing and other browser work. These are local resource measurements, not battery life, field Web Vitals or hardware-independent predictions.

| Visible and stationary | Before | Preview |
| --- | ---: | ---: |
| Canvas | 908×529 | 642×374 |
| WebGL draws/s | 59.95 | 19.98 |
| Animation milliseconds advanced/s | 119.90 | 119.89 |
| Chrome CPU ms/s | 202.70 | 94.21 |
| GPU render busy ms/s | 367.52 | 176.30 |
| Chrome CPU ms/s with SwiftShader instead | 4,099.11 | 5.70 |

SwiftShader still used 1,413 CPU ms/s in an earlier trial with just the cadence and resolution changes. The still frame eliminated recurring draws. A theme switch and a resize each produced one new draw. Both builds stopped recurring draws after scrolling past the hero. In a two-tab Chrome run with ANGLE Vulkan and Intel graphics the preview's clock stayed at 1691.37 ms while hidden and advanced by 42.56 ms in the first 400 ms back.

**Why not a timer?** An embedded Chromium window reported `document.hidden === false` but delivered no animation frames over 2.03 seconds. The initial 50 ms interval (`9c6062d`) still called `setFrame` 40 times. Holding animation callbacks for 700 ms in Chrome reproduced 14 unnecessary updates. The paint-driven version made zero draws, kept one callback pending and advanced just 12 shader milliseconds on resumption. The embedded browser subsequently delivered intermittent frames, with no updates inside three observed 1.00–1.02 s gaps. A timeout before each animation frame gave less even spacing in a local 60 Hz trial.

For visual comparison, hide the foreground and fix both renderers at `setFrame(1600)` on the same GPU. Compare the 1440×839 background screenshots pixel by pixel. Mean absolute channel differences were 0.295 (light) and 0.212 (dark) on a 0–255 scale. The 160,000-pixel trial saved more work but more than doubled the proportion of differences above five levels in light mode. The 240,000-pixel version kept those differences to 0.032% in light and 0.015% in dark. A fixed frame checks spatial quality; it cannot establish perceived smoothness.

## Loading the SQLite demo

See the [Trailhead playground checks](sqlite-playground.md#recheck) for current sample data and regression tests.

### Pausing at the playground link

Testing [the rebuilt playground](https://github.com/shreyam1008/dbterm/pull/27) on the public site exposed a difference between scrolling past the hero and following the **Try SQLite** link. The link left 31–55 px of the hero behind the sticky navigation. `isIntersecting` stayed true, so the background kept animating during database work. Require 5% of the shader field to intersect the viewport before loading or playing it. This covers the measured sliver without hard-coding header heights or attaching a scroll listener.

On local builds before and after this change, activate the shader, click **Try SQLite**, let scrolling settle and sample the shader clock on every animation frame for a second. In Linux Chrome 159 at widths 768, 900, 1024, 1440 and 1920, the clock advanced 20–21 times before and **zero** times after. It stayed paused through two relationship hops and resumed on return to the hero. On direct playground visits, following a key after the page settled fetched no renderer module. Scrolling up loaded it once on eligible screens. The visible renderer, its pixel budget and its 20 draws/s target are unchanged.

### Original deferral measurements

These measurements use the earlier users-and-orders sample.

The demo heading was close enough to trigger an early download even when the terminal was below the fold. Scrolling to the screenshot tour also crossed the trigger. The preview waits for at least 5% of the **workspace** to be visible and 120 ms of scroll inactivity. A direct `#playground` visit skips the delay once the workspace is in view. Explicit table or SQL requests take precedence over the default sample.

At 1440×900, 1920×1080 and 1920×1200, initial subresources fell from **1,450,677 to 355,550 bytes** before interaction or the five-second timer. Of those savings, 1,075,956 bytes are deferred SQLite JavaScript and WASM (462,407 bytes compressed separately with gzip level 9). These are sums of `PerformanceResourceTiming.decodedBodySize` at network idle, excluding the HTML, not CDN transfer sizes. At 2560×1440 the workspace was already visible and both builds opened it.

At five viewport sizes from 390×844 through 1920×1200, selecting **Screenshot tour** fetched no SQLite module. Scrolling back to the demo fetched it once and showed eight users. Also checked direct links, keyboard focus, a table selection made during startup, a Unicode query, refused writes and ten unchanged orders. Without `IntersectionObserver`, the demo loads immediately and the lightbox and chapter links still work.

Deferral exposed two keyboard races. Pressing `Alt+T` and moving down before startup could reset the table cursor to `users`. Pressing `Alt+R` could leave focus on the empty Results panel, so arrows did nothing when the cells appeared. Load the sample without resetting the cursor, and focus a cell only if focus is still on that panel. With the WASM response deliberately held, tested `Alt+R`, `Alt+F`, Tab, the command palette, moving away and cancellation at 1440×900 and 390×844.

## Recheck

1. Run `bun run --cwd site verify` and serve `site/dist` over localhost. Use a separate Chrome profile for each renderer. Check `SystemInfo.getInfo` before timing: default headless Chrome here chose SwiftShader, while `--use-gl=angle --use-angle=gl --ignore-gpu-blocklist` exercised Intel hardware.
2. Before navigation, count `WebGL2RenderingContext.drawArrays` calls and observe long tasks and layout shifts. Move the pointer after load. Sample the clock with `document.querySelector('[data-shader-field]').paperShaderMount.getCurrentFrame()` and the counters above. Repeat offscreen, on return and in a hidden tab.
3. Drive a three-second scroll from the top to 900 px past the hero and back with `requestAnimationFrame`. In three runs per build at 1440×900 and emulated 390×844 touch/DPR 3, neither build had a frame gap over 25 ms, a long task during scrolling or a layout shift. Median p95 gaps: 16.7 → 16.8 ms on desktop, 16.8 → 16.7 ms on mobile. A physical phone was not tested.
4. Check the network for the deferred chunk on a deep link, narrow screen, touch tablet, low hardware hints, Save-Data, reduced motion and high contrast. Check live preference toggles, including during import, batched visibility crossings, suspended animation callbacks, theme switching, delayed startup, removal and reinsertion, blocked module, denied WebGL and context loss. The local Chrome checks passed with no duplicate canvas, overflow or recurring draws on the fallback paths. The in-app Lighthouse checks scored 100 for accessibility, best practices and SEO; those audits do not measure rendering performance.
