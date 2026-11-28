// The resume editor's script (pages/admin/resume/index.astro). Replaces the
// JSON textarea with a form json-editor builds from the schema, saves the
// draft a moment after each change, reloads the preview after each save,
// and publishes or restores in place. Bundled only into that page.
import { JSONEditor } from "@json-editor/json-editor";
import { renderTitle } from "./resume-form";
import { toast, toastNext } from "./toast";

/** Drafts save themselves this long after the last change. */
const AUTOSAVE_MS = 1500;

interface Answer {
  revision?: number;
  version?: { version: number };
  warning?: string;
  error?: string;
}

async function post(action: string, body: unknown): Promise<{ status: number; body: Answer }> {
  try {
    const res = await fetch(`/admin/resume/${action}`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
    });
    return { status: res.status, body: await res.json().catch(() => ({ error: `The site answered ${res.status}.` })) };
  } catch {
    return { status: 0, body: { error: "Couldn't reach the site. Check your connection." } };
  }
}

export function bind(form: HTMLFormElement): () => void {
  const $ = <T extends Element>(sel: string) => form.querySelector<T>(sel)!;
  const statusEl = $<HTMLElement>("[data-status]");
  const textarea = $<HTMLTextAreaElement>("[data-json]");
  const preview = $<HTMLIFrameElement>("[data-preview]");
  const revisionInput = form.elements.namedItem("revision") as HTMLInputElement;
  const schema = JSON.parse($<HTMLScriptElement>("[data-schema]").textContent!);

  let revision = Number(revisionInput.value);
  let publishedRevision = Number(form.dataset.publishedRevision);
  let saved = textarea.value; // the JSON last saved, to tell real changes from re-renders
  let timer: ReturnType<typeof setTimeout> | undefined;
  let saving: Promise<boolean> | undefined;
  let conflicted = false;

  const holder = document.createElement("div");
  holder.className = "resume-form-fields";
  const jsonField = $<HTMLElement>("[data-json-field]");
  jsonField.hidden = true;
  jsonField.before(holder);
  form.classList.add("enhanced");
  // json-editor marks its inputs up with pattern and maxlength, some inside
  // collapsed items the browser can't point at; it validates itself.
  form.noValidate = true;

  const editor = new JSONEditor(holder, {
    schema,
    startval: JSON.parse(textarea.value),
    theme: "barebones",
    template: { compile: (template: string) => (vars: Record<string, unknown>) => renderTitle(template, vars) },
    iconlib: null,
    disable_edit_json: true,
    disable_properties: true,
    disable_array_delete_all_rows: true,
    disable_array_delete_last_row: true,
    prompt_before_delete: true,
    show_errors: "always",
  });

  const value = () => JSON.stringify(editor.getValue(), null, 2);

  const setStatus = (text: string) => {
    statusEl.textContent = `Draft · revision ${revision} · ${text}`;
  };
  const describe = () => (revision === publishedRevision ? "live" : "unpublished changes");

  /** Saves the draft if it changed. True when it's saved (or had nothing to save). */
  async function save(): Promise<boolean> {
    clearTimeout(timer);
    if (saving) await saving;
    if (conflicted) return false;
    const json = value();
    if (json === saved) return true;
    const problems = editor.validate();
    if (problems.length) {
      setStatus(`${problems.length} problem${problems.length > 1 ? "s" : ""} to fix before it saves`);
      return false;
    }
    setStatus("saving…");
    saving = post("save", { resume: JSON.parse(json), revision }).then(({ status, body }) => {
      if (status === 200) {
        revision = body.revision!;
        revisionInput.value = String(revision);
        saved = json;
        textarea.value = json;
        setStatus(describe());
        preview.contentWindow?.location.reload();
        return true;
      }
      if (status === 409) {
        conflicted = true;
        setStatus("changed elsewhere");
        toast({ kind: "error", title: "Not saved", detail: body.error, link: { href: "/admin/resume", label: "reload" } });
      } else {
        setStatus("not saved");
        toast({ kind: "error", title: "Not saved", detail: body.error });
      }
      return false;
    });
    const ok = await saving;
    saving = undefined;
    return ok;
  }

  editor.on("ready", () => {
    saved = value(); // json-editor's own formatting of the starting value
    let last = saved;
    editor.on("change", () => {
      // json-editor also says "change" when it only re-renders.
      const now = value();
      if (now === last) return;
      last = now;
      if (now === saved) return void setStatus(describe());
      setStatus("editing…");
      clearTimeout(timer);
      timer = setTimeout(save, AUTOSAVE_MS);
    });
  });

  async function publish() {
    if (!(await save())) return;
    if (revision === publishedRevision) {
      toast({ kind: "warn", title: "Nothing to publish", detail: "Readers already see this draft." });
      return;
    }
    setStatus("publishing…");
    const { status, body } = await post("publish", { revision });
    if (status !== 200) {
      setStatus(describe());
      toast({ kind: "error", title: "Not published", detail: body.error });
      return;
    }
    leaving = true;
    toastNext({ kind: body.warning ? "warn" : "ok", title: `Published · version ${body.version!.version}`, detail: body.warning });
    location.reload();
  }

  async function restore(version: number) {
    if (!confirm(`Publish version ${version} again, and make it the draft? Unpublished changes in the draft are replaced.`)) return;
    // The draft is about to be replaced, so unsaved edits are dropped, not saved.
    clearTimeout(timer);
    if (saving) await saving;
    const { status, body } = await post("restore", { version, revision });
    if (status !== 200) {
      toast({ kind: "error", title: "Not restored", detail: body.error });
      return;
    }
    leaving = true;
    toastNext({ kind: body.warning ? "warn" : "ok", title: `Restored version ${version} as version ${body.version!.version}`, detail: body.warning });
    location.reload();
  }

  async function reprint(version: number) {
    const { status, body } = await post("pdf", { version });
    if (status !== 202) return toast({ kind: "error", title: "Not printed", detail: body.error });
    leaving = true;
    toastNext({ kind: "ok", title: `Printing version ${version}`, detail: "Reload in a moment to see how it went." });
    location.reload();
  }

  const onSubmit = (e: SubmitEvent) => {
    e.preventDefault();
    const by = e.submitter as HTMLButtonElement | null;
    if (by?.name === "restore") return void restore(Number(by.value));
    if (by?.name === "pdf") return void reprint(Number(by.value));
    if (by?.value === "publish") return void publish();
    void save().then((ok) => ok && toast({ title: "Saved", detail: `Revision ${revision}` }));
  };

  // List items start collapsed (lib/resume-form.ts), but one just added is
  // there to be filled in: open it.
  const onAdd = (e: MouseEvent) => {
    const list = (e.target as Element).closest?.(".json-editor-btntype-add")?.closest<HTMLElement>('[data-schematype="array"]');
    const path = list?.dataset.schemapath;
    if (!path) return;
    // After json-editor's own handler has added the item (this one runs
    // first, in the capture phase, since json-editor stops the click).
    setTimeout(() => {
      const items = editor.getEditor(path)?.getValue() as unknown[] | undefined;
      const added = items?.length ? editor.getEditor(`${path}.${items.length - 1}`) : undefined;
      if (added?.collapsed) added.collapse_control?.click();
      added?.container?.querySelector<HTMLElement>("input[name], textarea[name]")?.focus();
    });
  };

  const onKey = (e: KeyboardEvent) => {
    if ((e.metaKey || e.ctrlKey) && e.key === "s") {
      e.preventDefault();
      void save();
    }
  };

  let leaving = false;
  const onBeforeUnload = (e: BeforeUnloadEvent) => {
    if (!leaving && !conflicted && (saving || value() !== saved)) e.preventDefault();
  };

  form.addEventListener("submit", onSubmit);
  holder.addEventListener("click", onAdd, true);
  document.addEventListener("keydown", onKey);
  window.addEventListener("beforeunload", onBeforeUnload);
  return () => {
    clearTimeout(timer);
    form.removeEventListener("submit", onSubmit);
    document.removeEventListener("keydown", onKey);
    window.removeEventListener("beforeunload", onBeforeUnload);
    editor.destroy();
  };
}
