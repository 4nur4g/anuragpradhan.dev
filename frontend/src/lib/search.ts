/** One line in the command menu (lib/command-menu.ts). */
export interface Entry {
  kind: "post" | "page" | "series" | "topic" | "link" | "action";
  title: string;
  /** A path, a URL, or an action's name. */
  href: string;
  /** Beside the title: a date, a count. */
  note?: string;
  /** Also searched, never shown. */
  text?: string;
  /** A post's colour on the homepage's shelf. */
  paper?: string;
  /** Its drawing, as one path, and the viewBox that fits it. */
  art?: string;
  box?: string;
}

const plain = (s: string) => s.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f'’]/g, "");

/** The entries every word of `query` is in, best first: words that start a
 *  word of the title, then words within it, then in the rest. Equals keep
 *  the order they came in. */
export function search(entries: Entry[], query: string, max = 12): Entry[] {
  const words = plain(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  const scored: { entry: Entry; score: number }[] = [];
  for (const entry of entries) {
    const title = plain(entry.title), rest = plain(entry.text ?? "");
    let score = title.startsWith(words.join(" ")) ? 5 : 0;
    for (const word of words) {
      const at = title.indexOf(word);
      if (title.split(/[^\p{L}\p{N}]+/u).some((t) => t.startsWith(word))) score += 4;
      else if (at >= 0) score += 2;
      else if (rest.includes(word)) score += 1;
      else { score = -1; break; }
    }
    if (score > 0) scored.push({ entry, score });
  }
  return scored.sort((a, b) => b.score - a.score).slice(0, max).map((s) => s.entry);
}
