// Who the site is about, for search engines: schema.org Person JSON-LD.
// sameAs mirrors the rel="me" links, which are the resume's contact links
// without the email address.

export interface ContactLink { label: string; name: string; href: string }

/** The links that are profiles elsewhere (everything but mailto:). */
export const profileLinks = (links: ContactLink[] | undefined) => (links ?? []).filter((l) => !l.href.startsWith("mailto:"));

export function person(siteURL: string, links: ContactLink[] | undefined) {
  return {
    "@context": "https://schema.org",
    "@type": "Person",
    name: "Anurag Pradhan",
    url: new URL("/", siteURL).href,
    jobTitle: "Software Engineer",
    worksFor: { "@type": "Organization", name: "Clueso", url: "https://clueso.io" },
    sameAs: profileLinks(links).map((l) => l.href),
  };
}
