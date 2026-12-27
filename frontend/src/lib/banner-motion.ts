// The homepage banner, alive: the contour map hero-banner.ts draws, worked
// out on the graphics card so the ground can move. It shifts a little by
// itself, a hill rises under the pointer, its rings opening round it, and a
// click sends a ripple out across the map.

export interface Terrain {
  /** Waves added up into the ground: height = size × sin(x·across + y·down + from), drifting by `drift` a second. */
  waves: { size: number; across: number; down: number; from: number; drift: number }[];
  /** The height between two lines, and which of them are drawn heavier. */
  step: number;
  heavy: number;
  /** The map's width in CSS px at the least, so a phone sees part of it. */
  least: number;
  /** The two ends of the colour, 0 to 255. */
  violet: number[];
  blue: number[];
}

const RIPPLES = 4;
/** Seconds a ripple lasts. */
const LIFE = 1.8;

const f = (n: number) => n.toFixed(4);
const rgb = (c: number[]) => `vec3(${c.map((n) => f(n / 255)).join(", ")})`;

const shader = ({ waves, step, heavy, least, violet, blue }: Terrain) => `
precision highp float;
uniform vec2 size, mouse;
uniform float time, hold, scale;
uniform vec3 ripples[${RIPPLES}];

float height(vec2 at) {
  vec2 p = at / max(size.x, ${f(least)});
  float h = ${waves.map((w) => `${f(w.size)} * sin(p.x * ${f(w.across)} + p.y * ${f(w.down)} + ${f(w.from)} + time * ${f(w.drift)})`).join("\n    + ")};
  // The hill under the pointer, steep enough to have rings of its own on
  // all but the steepest ground.
  vec2 away = at - mouse;
  h += hold * 1.0 * exp(-dot(away, away) / 6500.0);
  // Each ripple: a ridge travelling out, lower as it goes.
  for (int i = 0; i < ${RIPPLES}; i++) {
    float age = ripples[i].z;
    if (age < 0.0 || age > ${f(LIFE)}) continue;
    float off = (length(at - ripples[i].xy) - age * 420.0) / 42.0;
    h += 0.34 * exp(-off * off) * pow(1.0 - age / ${f(LIFE)}, 1.5);
  }
  return h;
}

void main() {
  vec2 at = vec2(gl_FragCoord.x, 0.0) / scale + vec2(0.0, size.y - gl_FragCoord.y / scale);
  float h = height(at);
  vec2 slope = vec2(height(at + vec2(0.5, 0.0)) - h, height(at + vec2(0.0, 0.5)) - h) * 2.0;
  // How far, in px, to the nearest line.
  float line = floor(h / ${f(step)} + 0.5);
  float far = abs(h - line * ${f(step)}) / max(length(slope), 0.0004);
  float bold = mod(line, ${f(heavy)}) < 0.5 ? 1.0 : 0.0;
  float half_ = mix(0.45, 0.8, bold), soft = 0.5 / scale;
  float alpha = (1.0 - smoothstep(half_ - soft, half_ + soft, far)) * mix(0.62, 1.0, bold);
  // The foot fades into the page.
  alpha *= 1.0 - clamp((at.y / size.y - 0.3) / 0.68, 0.0, 1.0);
  gl_FragColor = vec4(mix(${rgb(violet)}, ${rgb(blue)}, clamp(0.5 + line * 0.07, 0.0, 1.0)) * alpha, alpha);
}`;

/** Runs the banner on `canvas`, and returns how to stop it; undefined where
 *  there's no WebGL, with the canvas still unused. */
export function moveBanner(canvas: HTMLCanvasElement, terrain: Terrain): (() => void) | undefined {
  const gl = canvas.getContext("webgl", { antialias: false, depth: false });
  if (!gl) return;
  const program = gl.createProgram();
  for (const [type, source] of [
    [gl.VERTEX_SHADER, "attribute vec2 p; void main() { gl_Position = vec4(p, 0.0, 1.0); }"],
    [gl.FRAGMENT_SHADER, shader(terrain)],
  ] as const) {
    const s = gl.createShader(type)!;
    gl.shaderSource(s, source);
    gl.compileShader(s);
    gl.attachShader(program, s);
  }
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
    console.error("banner:", gl.getAttachedShaders(program)?.map((s) => gl.getShaderInfoLog(s)).join("\n"));
    return () => {};
  }
  gl.useProgram(program);
  // One triangle, larger than the canvas.
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
  const corner = gl.getAttribLocation(program, "p");
  gl.enableVertexAttribArray(corner);
  gl.vertexAttribPointer(corner, 2, gl.FLOAT, false, 0, 0);
  const at = (name: string) => gl.getUniformLocation(program, name);
  const where = { size: at("size"), mouse: at("mouse"), time: at("time"), hold: at("hold"), scale: at("scale"), ripples: at("ripples") };

  const pointer = { x: 0, y: 0 }, mouse = { x: 0, y: 0 };
  let scale = 1, over = false, hold = 0, time = 0, last = 0, frame = 0, seen = false;
  const ripples = Array.from({ length: RIPPLES }, () => ({ x: 0, y: 0, age: -1 }));
  let next = 0;

  const paint = (now: number) => {
    const dt = Math.min(0.05, (now - last) / 1000 || 0);
    last = now;
    time += dt;
    // The hill trails the pointer a little, and sinks more slowly than it rose.
    const follow = 1 - Math.exp(-dt * 10);
    mouse.x += (pointer.x - mouse.x) * follow;
    mouse.y += (pointer.y - mouse.y) * follow;
    hold += ((over ? 1 : 0) - hold) * (1 - Math.exp(-dt * (over ? 6 : 2.5)));
    for (const r of ripples) if (r.age >= 0) r.age = r.age > LIFE ? -1 : r.age + dt;
    gl.uniform2f(where.size, canvas.width / scale, canvas.height / scale);
    gl.uniform1f(where.scale, scale);
    gl.uniform2f(where.mouse, mouse.x, mouse.y);
    gl.uniform1f(where.time, time);
    gl.uniform1f(where.hold, hold);
    gl.uniform3fv(where.ripples, ripples.flatMap((r) => [r.x, r.y, r.age]));
    gl.drawArrays(gl.TRIANGLES, 0, 3);
    frame = seen ? requestAnimationFrame(paint) : 0;
  };
  const resize = () => {
    scale = Math.min(3, devicePixelRatio || 1);
    canvas.width = Math.round(canvas.clientWidth * scale);
    canvas.height = Math.round(canvas.clientHeight * scale);
    gl.viewport(0, 0, canvas.width, canvas.height);
  };

  const place = (e: MouseEvent) => {
    const r = canvas.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  };
  const listening = new AbortController(), on = { signal: listening.signal };
  canvas.addEventListener("pointermove", (e) => {
    if (e.pointerType !== "mouse") return;
    Object.assign(pointer, place(e));
    // Rises where it entered, not dragged there from where it last was.
    if (!over && hold < 0.05) Object.assign(mouse, pointer);
    over = true;
  }, on);
  canvas.addEventListener("pointerleave", () => { over = false; }, on);
  canvas.addEventListener("click", (e) => { ripples[next++ % RIPPLES] = { ...place(e), age: 0 }; }, on);

  const sized = new ResizeObserver(resize);
  sized.observe(canvas);
  resize();
  // Only while it's on screen. (A hidden tab gets no frames anyway.)
  const watched = new IntersectionObserver(([entry]) => {
    seen = entry.isIntersecting;
    if (seen && !frame) frame = requestAnimationFrame(paint);
  });
  watched.observe(canvas);

  return () => {
    seen = false;
    cancelAnimationFrame(frame);
    listening.abort();
    sized.disconnect();
    watched.disconnect();
    gl.getExtension("WEBGL_lose_context")?.loseContext();
  };
}
