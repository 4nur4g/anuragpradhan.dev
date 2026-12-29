// Small pieces of how the resume is shown, on /resume and in resume.pdf
// (components/resume/).

/** A project link's words: "github" for a repository, otherwise the site's
 *  own name ("spintalk.tv"), so the link says where it goes. */
export function linkText(url: string): string {
  let host: string;
  try {
    host = new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return url;
  }
  return host === "github.com" ? "github" : host;
}

/** The year in a resume date ("Jul 2016" → "2016"). A date without one
 *  ("Present") stays as written. */
export function yearOf(date: string): string {
  return /\b\d{4}\b/.exec(date)?.[0] ?? date;
}
