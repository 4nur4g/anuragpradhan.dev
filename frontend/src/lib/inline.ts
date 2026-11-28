// The inline markdown a resume bullet may use: **bold**, *italic* and
// [text](https://link). Nothing else is special, and a marker without its
// pair stays as typed. Rendered by components/resume/Inline.astro; the
// tokens are plain data, so nothing here can inject markup.

export type Token =
  | { type: "text" | "strong" | "em"; text: string }
  | { type: "link"; text: string; href: string };

// Bold before italic, so "**" isn't read as two italics. Links go to https
// or mailto only, like every other link on the resume.
const INLINE = /\*\*(\S(?:.*?\S)?)\*\*|\*(\S(?:.*?\S)?)\*|\[([^\]\n]+)\]\(((?:https:\/\/|mailto:)[^\s)]+)\)/g;

export function parseInline(source: string): Token[] {
  const tokens: Token[] = [];
  const text = (s: string) => {
    if (!s) return;
    const last = tokens.at(-1);
    if (last?.type === "text") last.text += s;
    else tokens.push({ type: "text", text: s });
  };
  let at = 0;
  for (const m of source.matchAll(INLINE)) {
    text(source.slice(at, m.index));
    if (m[1] !== undefined) tokens.push({ type: "strong", text: m[1] });
    else if (m[2] !== undefined) tokens.push({ type: "em", text: m[2] });
    else tokens.push({ type: "link", text: m[3]!, href: m[4]! });
    at = m.index + m[0].length;
  }
  text(source.slice(at));
  return tokens;
}

/** The text alone, markers dropped: for titles and counts. */
export const plainText = (source: string) => parseInline(source).map((t) => t.text).join("");
