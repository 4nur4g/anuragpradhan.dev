// Generated from schema/resume.schema.json by scripts/gen-types.mjs. Do not edit:
// change the schema and run `pnpm gen:types` from the repository root.

/**
 * A section of the resume. A new kind of section is a new value here, a new top-level property, and a component in frontend/src/components/resume/.
 *
 * This interface was referenced by `Resume`'s JSON-Schema
 * via the `definition` "SectionKey".
 */
export type SectionKey = "experience" | "projects" | "skills" | "education";

/**
 * The resume on /resume and in resume.pdf. Edit this file, then run `pnpm gen:types` from the repository root. Keywords go-jsonschema can't express (oneOf, anyOf, const, uniqueItems) are left out on purpose; internal/resume checks the rest by hand.
 */
export interface Resume {
  /**
   * Bumped when a change to this file breaks stored resumes; internal/resume upgrades old ones when it reads them. 2: a bullet is one string with inline markdown, not {lead, text}.
   */
  schema_version: 2;
  name: string;
  /**
   * Where the live version lives; the PDF's ".dev" after the name links here.
   */
  site: string;
  tagline: string;
  /**
   * @maxItems 10
   */
  links: Link[];
  layout: Layout;
  /**
   * @maxItems 20
   */
  experience: Role[];
  /**
   * @maxItems 20
   */
  projects: Project[];
  /**
   * @maxItems 20
   */
  skills: Skill[];
  /**
   * @maxItems 10
   */
  education: Education[];
}
/**
 * This interface was referenced by `Resume`'s JSON-Schema
 * via the `definition` "Link".
 */
export interface Link {
  /**
   * Shown on screen. Also picks the homepage icon: email, github, linkedin or x.
   */
  label: string;
  /**
   * Proper name, read out for the homepage's icon-only links.
   */
  name: string;
  href: string;
  /**
   * What the PDF shows instead of the label.
   */
  print: string;
}
/**
 * Which sections appear, and where. On paper, and on a screen from 1180px wide, there are two columns, main and side; on a narrower screen there is one, in screen order. A section left out of all three lists is hidden.
 *
 * This interface was referenced by `Resume`'s JSON-Schema
 * via the `definition` "Layout".
 */
export interface Layout {
  /**
   * @maxItems 4
   */
  main: SectionKey[];
  /**
   * @maxItems 4
   */
  side: SectionKey[];
  /**
   * Every section in main and side, each once, in the order a phone or a narrow window shows them.
   *
   * @maxItems 4
   */
  screen: SectionKey[];
}
/**
 * This interface was referenced by `Resume`'s JSON-Schema
 * via the `definition` "Role".
 */
export interface Role {
  title: string;
  org: string;
  /**
   * One line on what the company does, shown under the role.
   */
  org_note?: string;
  start: string;
  end: string;
  location: string;
  /**
   * One per bullet. Inline markdown: **bold**, *italic*, [text](https://link).
   *
   * @maxItems 10
   */
  bullets: string[];
  /**
   * Shown only to a signed-in admin, never to readers or in the PDF. For an entry that still has TODOs in it.
   */
  draft?: boolean;
}
/**
 * This interface was referenced by `Resume`'s JSON-Schema
 * via the `definition` "Project".
 */
export interface Project {
  name: string;
  /**
   * The repository or the site, linked beside the name as "github" for a GitHub address and as its hostname otherwise.
   */
  url?: string;
  /**
   * @maxItems 15
   */
  stack: string[];
  /**
   * One per bullet. Inline markdown: **bold**, *italic*, [text](https://link).
   *
   * @maxItems 10
   */
  bullets: string[];
}
/**
 * This interface was referenced by `Resume`'s JSON-Schema
 * via the `definition` "Skill".
 */
export interface Skill {
  area: string;
  /**
   * Comma-separated.
   */
  items: string;
}
/**
 * This interface was referenced by `Resume`'s JSON-Schema
 * via the `definition` "Education".
 */
export interface Education {
  degree: string;
  school: string;
  start: string;
  end: string;
  location: string;
  /**
   * The school's logo, shown beside the entry on screen and in the PDF. A file bundled with the site under frontend/public/logos/, as a path such as /logos/iit-roorkee.svg: never an outside URL, so nothing third-party loads when the page is read.
   */
  logo?: string;
}
