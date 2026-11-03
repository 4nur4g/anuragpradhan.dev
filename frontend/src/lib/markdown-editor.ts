// The editor's writing surface: CodeMirror 6 with markdown, set in the
// post's own type. Headings show at their size and emphasis as itself, with
// the markdown marks kept but dimmed, as in iA Writer. Loaded on demand by
// components/Editor.astro, so only the editor pages fetch it.
import { history, defaultKeymap, historyKeymap } from "@codemirror/commands";
import { markdown } from "@codemirror/lang-markdown";
import { HighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { EditorState } from "@codemirror/state";
import { EditorView, keymap, placeholder } from "@codemirror/view";
import { tags as t } from "@lezer/highlight";

/** What the editor script needs from the writing surface. */
export interface Surface {
  get(): string;
  set(text: string): void;
  /** Replaces the selection with text and puts the cursor after it. */
  insert(text: string): void;
  /** Moves the cursor to the point under a drop. */
  caretAt(x: number, y: number): void;
  /** The text before the cursor, to decide how much space an insert needs. */
  before(): string;
  focus(): void;
  destroy(): void;
}

const highlight = HighlightStyle.define([
  { tag: t.heading1, fontFamily: "var(--font-display)", fontSize: "1.6em", fontWeight: "600", color: "var(--fg-heading)" },
  { tag: t.heading2, fontFamily: "var(--font-display)", fontSize: "1.3em", fontWeight: "600", color: "var(--fg-heading)" },
  { tag: [t.heading3, t.heading4, t.heading5, t.heading6], fontFamily: "var(--font-display)", fontWeight: "600", color: "var(--fg-heading)" },
  { tag: t.strong, fontWeight: "650", color: "var(--fg-heading)" },
  { tag: t.emphasis, fontStyle: "italic" },
  { tag: t.strikethrough, textDecoration: "line-through" },
  { tag: t.link, color: "var(--link)" },
  { tag: t.url, color: "var(--fg-faint)" },
  { tag: t.quote, color: "var(--fg-muted)" },
  { tag: t.monospace, fontFamily: "var(--font-mono)", fontSize: "0.88em" },
  // A code fence's language, after the backticks.
  { tag: t.labelName, fontFamily: "var(--font-mono)", fontSize: "0.88em", color: "var(--fg-faint)" },
  // The marks themselves: #, *, `, >, list bullets, link brackets.
  { tag: [t.processingInstruction, t.contentSeparator], color: "var(--fg-faint)", opacity: "0.7" },
]);

const theme = EditorView.theme({
  "&": { fontSize: "17px", backgroundColor: "transparent", color: "var(--fg)" },
  "&.cm-focused": { outline: "none" },
  ".cm-scroller": { fontFamily: "var(--font-sans)", lineHeight: "1.7", overflow: "visible" },
  ".cm-content": { padding: "0 0 40vh", caretColor: "var(--link)" },
  ".cm-line": { padding: "0" },
  ".cm-placeholder": { color: "var(--fg-faint)" },
  "&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection": { backgroundColor: "var(--selection)" },
  ".cm-cursor": { borderLeftColor: "var(--link)", borderLeftWidth: "2px" },
});

/**
 * Puts CodeMirror where the textarea is, and keeps the textarea's value in
 * step, firing its input event, so the form and its listeners see each edit.
 */
export function mount(
  textarea: HTMLTextAreaElement,
  handlers: { paste(e: ClipboardEvent): boolean; drop(e: DragEvent): boolean; dragging(on: boolean): void },
): Surface {
  const view = new EditorView({
    parent: textarea.parentElement!,
    state: EditorState.create({
      doc: textarea.value,
      extensions: [
        history(),
        keymap.of([...defaultKeymap, ...historyKeymap]),
        markdown(),
        syntaxHighlighting(highlight),
        theme,
        EditorView.lineWrapping,
        placeholder("Write…"),
        EditorView.contentAttributes.of({ spellcheck: "true", autocorrect: "on", "aria-label": "Post body (markdown)" }),
        EditorView.updateListener.of((u) => {
          if (!u.docChanged) return;
          textarea.value = u.state.doc.toString();
          textarea.dispatchEvent(new Event("input", { bubbles: true }));
        }),
        EditorView.domEventHandlers({
          paste: (e) => handlers.paste(e),
          drop: (e) => { handlers.dragging(false); return handlers.drop(e); },
          dragover: () => { handlers.dragging(true); return false; },
          dragleave: () => { handlers.dragging(false); return false; },
        }),
      ],
    }),
  });
  textarea.parentElement!.insertBefore(view.dom, textarea);
  textarea.hidden = true;

  return {
    get: () => view.state.doc.toString(),
    set: (text) => view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } }),
    insert: (text) => {
      view.dispatch(view.state.replaceSelection(text));
      view.focus();
    },
    caretAt: (x, y) => {
      const pos = view.posAtCoords({ x, y });
      if (pos !== null) view.dispatch({ selection: { anchor: pos } });
    },
    before: () => view.state.sliceDoc(0, view.state.selection.main.from),
    focus: () => view.focus(),
    destroy: () => { view.destroy(); textarea.hidden = false; },
  };
}
