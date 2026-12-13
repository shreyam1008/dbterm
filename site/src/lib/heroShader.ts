import {
  ShaderFitOptions,
  ShaderMount,
  getShaderColorFromString,
  neuroNoiseFragmentShader,
} from "@paper-design/shaders";

const themeUniforms = (dark: boolean) =>
  dark
    ? {
        u_colorFront: getShaderColorFromString("rgba(126, 211, 150, 0.32)"),
        u_colorMid: getShaderColorFromString("rgba(238, 171, 108, 0.2)"),
        u_colorBack: getShaderColorFromString("rgba(9, 18, 13, 0)"),
        u_brightness: 0.42,
        u_contrast: 0.58,
      }
    : {
        u_colorFront: getShaderColorFromString("rgba(26, 112, 72, 0.28)"),
        u_colorMid: getShaderColorFromString("rgba(207, 118, 67, 0.18)"),
        u_colorBack: getShaderColorFromString("rgba(248, 246, 238, 0)"),
        u_brightness: 0.34,
        u_contrast: 0.62,
      };

export function createHeroShader(element: HTMLElement, onContextLost: () => void) {
  const isDark = () => document.documentElement.dataset.theme === "dark";
  let dark = isDark();
  const mount = new ShaderMount(
    element,
    neuroNoiseFragmentShader,
    {
      u_fit: ShaderFitOptions.none,
      u_scale: 1.08,
      u_rotation: -7,
      u_originX: 0.5,
      u_originY: 0.5,
      u_offsetX: 0.18,
      u_offsetY: -0.08,
      u_worldWidth: 0,
      u_worldHeight: 0,
      ...themeUniforms(dark),
    },
    {
      alpha: true,
      antialias: false,
      depth: false,
      stencil: false,
      premultipliedAlpha: true,
      powerPreference: "low-power",
      failIfMajorPerformanceCaveat: true,
    },
    0, // Disable the display-rate loop; this slow background needs only 20 fps.
    1600,
    0.75,
    240_000,
  );
  mount.canvasElement.addEventListener("webglcontextlost", onContextLost);
  // Some browsers still grant a software context despite the performance
  // caveat flag. Keep the initial pattern and theme updates, without a loop.
  const gl = mount.canvasElement.getContext("webgl2");
  const info = gl?.getExtension("WEBGL_debug_renderer_info");
  const software = gl && info && /swiftshader|llvmpipe|softpipe|software rasterizer|microsoft basic render/i.test(
    gl.getParameter(info.UNMASKED_RENDERER_WEBGL),
  );
  let timer: number | undefined;
  const updateTheme = () => {
    if (dark === isDark()) return;
    dark = isDark();
    mount.setUniforms(themeUniforms(dark));
  };
  const pause = () => {
    window.clearInterval(timer);
    timer = undefined;
    document.removeEventListener("dbterm:theme", updateTheme);
  };
  return {
    play() {
      if (timer !== undefined) return;
      updateTheme();
      document.addEventListener("dbterm:theme", updateTheme);
      if (software) return;
      const start = performance.now();
      const frame = mount.getCurrentFrame();
      // Preserve the original speed across timer jitter; exclude paused time.
      timer = window.setInterval(() => mount.setFrame(frame + (performance.now() - start) * 0.12), 50);
    },
    pause,
    dispose() {
      pause();
      mount.canvasElement.removeEventListener("webglcontextlost", onContextLost);
      mount.dispose();
    },
  };
}
