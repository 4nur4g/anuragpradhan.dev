// The resume editor's script (pages/admin/resume/index.astro). Replaces the
// JSON textarea with the form lib/resume-fields.ts builds from the schema,
// saves the draft a moment after each change, reloads the preview after
// each save, and publishes or restores in place. Bundled only into that page.
import { swapText } from "./motion";
import { buildForm } from "./resume-fields";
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
  holder.className = "rf";
  const jsonField = $<HTMLElement>("[data-json-field]");
  jsonField.hidden = true;
  jsonField.before(holder);
  form.classList.add("enhanced");
  // The form checks itself against the schema, and says what's wrong beside
  // the field; the browser's own checks would only get in the way.
  form.noValidate = true;

  const ui = buildForm(holder, schema, JSON.parse(textarea.value), () => {
    const now = value();
    if (now === saved) return void setStatus(describe());
    setStatus("editing…");
    clearTimeout(timer);
    timer = setTimeout(save, AUTOSAVE_MS);
  });

  const value = () => JSON.stringify(ui.value(), null, 2);
  saved = value();

  const setStatus = (text: string) => {
    swapText(statusEl, `Draft · revision ${revision} · ${text}`);
  };
  const describe = () => (revision === publishedRevision ? "live" : "unpublished changes");

  /** Saves the draft if it changed. True when it's saved (or had nothing to save). */
  async function save(explicit = false): Promise<boolean> {
    clearTimeout(timer);
    if (saving) await saving;
    if (conflicted) return false;
    const json = value();
    if (json === saved) return true;
    const problems = ui.problems().length;
    if (problems) {
      setStatus(`${problems} field${problems > 1 ? "s need" : " needs"} attention before it saves`);
      if (explicit) ui.reveal();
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
        reloadPreview();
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

  /** Reloads the preview where it was scrolled to, not back at the top. */
  function reloadPreview(): void {
    const win = preview.contentWindow;
    if (!win) return;
    const y = win.scrollY;
    preview.addEventListener("load", () => preview.contentWindow?.scrollTo(0, y), { once: true });
    win.location.reload();
  }

  async function publish() {
    if (!(await save(true))) return;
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
    void save(true).then((ok) => ok && toast({ title: "Saved", detail: `Revision ${revision}` }));
  };

  const onKey = (e: KeyboardEvent) => {
    if ((e.metaKey || e.ctrlKey) && e.key === "s") {
      e.preventDefault();
      void save(true);
    }
  };

  let leaving = false;
  const onBeforeUnload = (e: BeforeUnloadEvent) => {
    if (!leaving && !conflicted && (saving || value() !== saved)) e.preventDefault();
  };

  form.addEventListener("submit", onSubmit);
  document.addEventListener("keydown", onKey);
  window.addEventListener("beforeunload", onBeforeUnload);
  return () => {
    clearTimeout(timer);
    form.removeEventListener("submit", onSubmit);
    document.removeEventListener("keydown", onKey);
    window.removeEventListener("beforeunload", onBeforeUnload);
    holder.remove();
    jsonField.hidden = false;
  };
}
