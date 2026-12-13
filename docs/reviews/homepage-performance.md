# Homepage background performance

13 December 2026 · Development build after v0.13.0 Tamor

The animated background on the homepage is a WebGL2 noise field over CSS gradients. The same shader, colors, pattern placement and animation speed are in the preview. The old JavaScript was byte-identical on the live site and in the local baseline (`bbf262a`, SHA-256 `830c054c85c1490cd6c6da38aa3392d7130417c0566bb40bda5d5aaa42aff36f`). The comparison used **two local production builds of the same page** so neither network latency nor differences in the released homepage enter the timings.

## What changed

- Load the renderer on first interaction or after five seconds, only when the background is in view and the page is visible. The old code delayed initialization but still downloaded the renderer immediately. Initial JavaScript for the effect fell from 21,351 to 1,639 bytes (6,779 to 858 bytes with gzip level 9). An eligible visit also fetches 20,813 bytes later (6,622 gzip). The split reduces initial transfer, not total transfer for a visit that activates the effect.
- Skip that download on narrow or coarse-pointer screens, with reduced motion, higher contrast, forced colors, Save-Data or low hardware hints. Respect changes while the page is open. Keep the CSS fallback if the module or WebGL fails.
- Use a 240,000-pixel target instead of 480,000, and update the shader at 20 Hz rather than the display refresh rate. Advance time by 0.12 × visible elapsed time. Pause when hidden or out of view. This clock does not limit scrolling or other UI updates.
- Ask WebGL to avoid major performance caveats. Some browsers still grant software contexts. When a known software renderer is identifiable locally, draw the pattern once and refresh it on theme or size changes. No renderer information is sent anywhere.

## Measurements

Chrome 159.0.8154.58, Linux, 1440×900 at DPR 1, Intel integrated graphics (ARL), ANGLE OpenGL ES 3.2 / Mesa 26.2.4. Medians of three 3.5-second samples per build in alternating order after activation and 850 ms warmup. CPU is the sum of Chrome process CPU seconds from `SystemInfo.getProcessInfo` divided by wall time; it can exceed one core. GPU is the Chrome GPU process's Linux `drm-engine-render` counter delta, counting each `drm-client-id` once. Both include compositing and other browser work. These are local resource measurements, not battery life, field Web Vitals or hardware-independent predictions.

| Visible and stationary | Before | Preview |
| --- | ---: | ---: |
| Canvas | 908×529 | 642×374 |
| WebGL draws/s | 59.95 | 19.98 |
| Animation milliseconds advanced/s | 119.88 | 119.86 |
| Chrome CPU ms/s | 279.74 | 111.27 |
| GPU render busy ms/s | 643.77 | 246.69 |
| Chrome CPU ms/s with SwiftShader instead | 4,154.77 | 5.71 |

SwiftShader still used 1,413 CPU ms/s with just the cadence and resolution changes. This is why the software path uses a still frame. Both builds stopped recurring draws after scrolling past the hero. In a separate two-tab Chrome run with ANGLE Vulkan and Intel graphics the preview's animation clock stayed at 1690.01 ms throughout the hidden period and resumed at the original rate.

For visual comparison, hide the foreground and fix both renderers at `setFrame(1600)` on the same GPU. Compare the 1440×839 background screenshots pixel by pixel. Mean absolute channel differences were 0.295 (light) and 0.212 (dark) on a 0–255 scale. The 160,000-pixel trial saved more work but more than doubled the proportion of differences above five levels in light mode. The 240,000-pixel version kept those differences to 0.032% in light and 0.015% in dark. A fixed frame checks spatial quality; it cannot establish perceived smoothness.

## Recheck

1. Run `bun run --cwd site verify` and serve `site/dist` over localhost. Use a separate Chrome profile for each renderer. Check `SystemInfo.getInfo` before timing: default headless Chrome here chose SwiftShader, while `--use-gl=angle --use-angle=gl --ignore-gpu-blocklist` exercised Intel hardware.
2. Before navigation, count `WebGL2RenderingContext.drawArrays` calls and observe long tasks and layout shifts. Move the pointer after load. Sample the clock with `document.querySelector('[data-shader-field]').paperShaderMount.getCurrentFrame()` and the counters above. Repeat offscreen, on return and in a hidden tab.
3. Drive a three-second scroll from the top to 900 px past the hero and back with `requestAnimationFrame`. In three runs per build at 1440×900 and emulated 390×844 touch/DPR 3, neither build had a frame gap over 25 ms, a long task during scrolling or a layout shift. Median p95 gaps: 16.8 → 16.7 ms on desktop, 16.7 → 16.7 ms on mobile. A physical phone was not tested.
4. Check the network for the deferred chunk on a deep link, narrow screen, touch tablet, low hardware hints, Save-Data, reduced motion and high contrast. Check live preference toggles, including during import, theme switching, delayed startup, removal and reinsertion, blocked module, denied WebGL and context loss. The local Chrome checks passed with no duplicate canvas, overflow or recurring draws on the fallback paths.
