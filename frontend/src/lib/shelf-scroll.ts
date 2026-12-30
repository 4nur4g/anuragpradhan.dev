// A shelf wider than its window (components/Bookshelf.astro) scrolls
// sideways. Its edges fade while there's more past them, so it's plain
// there's more to see, and a book opened from the list under it is brought
// into view. The open book is put in view before the first paint by an
// inline script in Bookshelf.astro; after a view switch, by revealOpen.

const FADE = 40;
const bound = new WeakSet<HTMLElement>();

function fade(shelf: HTMLElement) {
  const max = shelf.scrollWidth - shelf.clientWidth;
  shelf.style.setProperty("--more-left", shelf.scrollLeft > 1 ? `${FADE}px` : "0px");
  shelf.style.setProperty("--more-right", max - shelf.scrollLeft > 1 ? `${FADE}px` : "0px");
}

const smooth = () => (matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth");

/** Scrolls the book's shelf, and only its shelf, until the book is in view. */
export function showBook(book: HTMLElement, behavior: ScrollBehavior = smooth()) {
  const shelf = book.closest<HTMLElement>("[data-shelf]");
  if (!shelf || shelf.scrollWidth <= shelf.clientWidth) return;
  const left = book.getBoundingClientRect().left - shelf.getBoundingClientRect().left;
  // The open book's full width, not its width mid-turn.
  const width = Math.max(book.offsetWidth, parseFloat(getComputedStyle(book).getPropertyValue("--cover")) || 0);
  if (left >= 0 && left + width <= shelf.clientWidth) return;
  shelf.scrollTo({ left: Math.max(0, shelf.scrollLeft + left - 56), behavior });
}

/** After the shelf is replaced (a view switch): the open book in view, at once. */
export function revealOpen(root: ParentNode = document) {
  const book = root.querySelector<HTMLElement>("[data-shelf] .book.is-open");
  if (book) showBook(book, "instant");
  settleShelves();
}

/** Binds each shelf's fades once, and sets them now. */
export function settleShelves() {
  for (const shelf of document.querySelectorAll<HTMLElement>("[data-shelf]")) {
    fade(shelf);
    if (bound.has(shelf)) continue;
    bound.add(shelf);
    shelf.addEventListener("scroll", () => fade(shelf), { passive: true });
    const sized = new ResizeObserver(() => fade(shelf));
    sized.observe(shelf);
    if (shelf.firstElementChild) sized.observe(shelf.firstElementChild);
  }
}
