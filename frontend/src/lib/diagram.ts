// Mermaid diagrams, drawn in the editor's browser. Readers never load this:
// the editor draws each ```mermaid block twice (light and dark), the API
// stores both (backend/internal/publishing/diagrams.go) and the post page
// shows them inline, picking one with CSS. mermaid.js itself is fetched
// only when there's a diagram to draw.
import type { MermaidConfig } from "mermaid";

export interface Drawn {
  light: string;
  dark: string;
}

// The site's colours (global.css), as mermaid's "base" theme takes them:
// near-black ink on the warm paper, nodes on --surface, borders a shade
// deeper than --hairline and warm grey lines. The banner's blue (--accent)
// appears only as a faint tint on notes, like a note in the margin: a
// diagram is content, so it stays quiet. Dark diagrams set all their text
// in --fg-heading. Text in every box is over 13:1.
// Changing these changes new drawings only: bump DiagramStyle in
// backend/internal/render/diagram.go to have every diagram drawn again.
const light = {
  background: "#fffefb",
  primaryColor: "#efece4",
  primaryTextColor: "#111111",
  primaryBorderColor: "#a8a294",
  secondaryColor: "#e6e3dc",
  tertiaryColor: "#fffefb",
  lineColor: "#77726a",
  textColor: "#111111",
  noteBkgColor: "#eef0f6",
  noteBorderColor: "#aebadd",
  noteTextColor: "#111111",
  edgeLabelBackground: "#fffefb",
  clusterBkg: "#f8f6f1",
  clusterBorder: "#d6d1c4",
};
const dark = {
  darkMode: true,
  background: "#17181b",
  primaryColor: "#232426",
  primaryTextColor: "#f2f1f1",
  primaryBorderColor: "#4f525a",
  secondaryColor: "#1d1f23",
  tertiaryColor: "#17181b",
  lineColor: "#8f8d95",
  textColor: "#f2f1f1",
  noteBkgColor: "#212636",
  noteBorderColor: "#3b4a79",
  noteTextColor: "#f2f1f1",
  edgeLabelBackground: "#17181b",
  clusterBkg: "#1c1d20",
  clusterBorder: "#30333a",
};

const config = (themeVariables: Record<string, unknown>, fontFamily: string): MermaidConfig => ({
  startOnLoad: false,
  // Labels as SVG text, not HTML: the API refuses <foreignObject>.
  securityLevel: "strict",
  htmlLabels: false,
  suppressErrorRendering: true,
  theme: "base",
  // mermaid 12's default look shouts its labels in capitals and adds shadows.
  look: "classic",
  // The page's own font, so labels are measured as readers will see them.
  fontFamily,
  themeVariables: { ...themeVariables, fontFamily },
});

let loading: Promise<typeof import("mermaid").default> | undefined;
const mermaid = () => (loading ??= import("mermaid").then((m) => m.default));

// mermaid's settings are global, so drawings are made one at a time.
let queue: Promise<unknown> = Promise.resolve();
const serial = <T>(job: () => Promise<T>): Promise<T> => {
  const next = queue.then(job, job);
  queue = next.catch(() => {});
  return next;
};

// Ids must be unique on the page: mermaid scopes each drawing's CSS by it.
const newId = () => "d" + [...crypto.getRandomValues(new Uint8Array(5))].map((b) => b.toString(16).padStart(2, "0")).join("");

const drawings = new Map<string, Promise<Drawn>>();

/** Draws one diagram for both themes. Rejects with mermaid's message if it doesn't parse. */
export function drawMermaid(source: string): Promise<Drawn> {
  let p = drawings.get(source);
  if (!p) {
    p = serial(async () => {
      const m = await mermaid();
      await document.fonts.ready;
      const font = getComputedStyle(document.body).fontFamily;
      await m.parse(source); // throws a readable error before anything is drawn
      const id = newId();
      m.initialize(config(light, font));
      const l = await m.render(`${id}-l`, source);
      m.initialize(config(dark, font));
      const d = await m.render(`${id}-d`, source);
      return { light: l.svg, dark: d.svg };
    });
    drawings.set(source, p);
    p.catch(() => drawings.delete(source)); // a retry may succeed
    // Typing in a diagram draws it afresh at every pause: keep only the latest few.
    if (drawings.size > 24) drawings.delete(drawings.keys().next().value!);
  }
  return p;
}

export const message = (e: unknown) => (e instanceof Error ? e.message : String(e)).trim().split("\n").slice(0, 4).join("\n");

/**
 * Draws, in place, the mermaid code blocks in the editor's preview that the
 * server had no drawing for. The block keeps its node (the preview patches
 * by node), and gains the drawing or the reason there isn't one.
 */
export async function drawPreview(root: HTMLElement): Promise<void> {
  const blocks = root.querySelectorAll<HTMLElement>('.code-block[data-lang="mermaid"]:not([data-drawing])');
  await Promise.all(
    [...blocks].map(async (block) => {
      block.dataset.drawing = "";
      const source = block.querySelector("code")?.textContent ?? "";
      try {
        const { light, dark } = await drawMermaid(source);
        const scroll = document.createElement("div");
        scroll.className = "diagram-scroll";
        scroll.innerHTML = `<div class="diagram-light">${light}</div><div class="diagram-dark">${dark}</div>`;
        block.append(scroll);
        block.classList.add("drawn");
      } catch (e) {
        const p = document.createElement("p");
        p.className = "diagram-error";
        p.textContent = `Diagram not drawn: ${message(e)}`;
        block.prepend(p);
      }
    }),
  );
}

/** Outcome of storing a post's missing drawings. */
export interface Filled {
  drawn: number;
  failed: { source: string; error: string }[];
  warning?: string;
}

/**
 * Draws and stores every diagram in a post that the server has no drawing
 * for. skip lists sources already known not to draw, so autosaves don't
 * retry them until they change.
 */
export async function fillMissing(slug: string, markdown: string, skip: Set<string> = new Set()): Promise<Filled> {
  const out: Filled = { drawn: 0, failed: [] };
  const url = `/admin/diagrams/${encodeURIComponent(slug)}`;
  const res = await fetch(url, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ markdown }),
  });
  if (!res.ok) throw new Error(`Couldn't list diagrams (${res.status}).`);
  const { missing } = (await res.json()) as { missing: string[] };
  for (const source of missing) {
    if (skip.has(source)) continue;
    try {
      const { light, dark } = await drawMermaid(source);
      const put = await fetch(url, {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ source, light, dark }),
      });
      const body = await put.json().catch(() => ({}));
      if (!put.ok) throw new Error(body.error ?? `Couldn't store the diagram (${put.status}).`);
      if (body.warning) out.warning = body.warning;
      out.drawn++;
    } catch (e) {
      out.failed.push({ source, error: message(e) });
    }
  }
  return out;
}
