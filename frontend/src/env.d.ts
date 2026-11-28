declare namespace App {
  interface Locals {
    /** A valid admin session came with the request (src/middleware.ts). */
    admin: boolean;
    /** A valid ?print= token came with the request: the resume version to
     *  render for the PDF printer (src/lib/print.ts). */
    printVersion?: number;
  }
}

// The resume editor's form builder (src/lib/resume-editor.ts). It ships no
// types; this is the part we use.
declare module "@json-editor/json-editor" {
  export class JSONEditor {
    constructor(element: Element, options: Record<string, unknown>);
    on(event: "ready" | "change", fn: () => void): void;
    getValue(): unknown;
    validate(): { path: string; property: string; message: string }[];
    setOption(name: string, value: unknown): void;
    /** The editor of one value, by path: "root.experience.0". */
    getEditor(path: string):
      | { getValue(): unknown; collapsed?: boolean; collapse_control?: HTMLElement; container?: HTMLElement }
      | undefined;
    destroy(): void;
  }
}
