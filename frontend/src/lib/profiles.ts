// What the homepage's contact icons show on hover: a small profile card per
// network, keyed by the resume link's label. Numbers are a snapshot taken by
// hand (GitHub's API, X's public profile) on 2026-12-13; update them here.
// A network without public counts (LinkedIn) leaves `stats` empty and says
// who and where instead. Email has no card: the address is the whole story.

export interface ProfileStat {
  value: string;
  label: string;
}

export interface Profile {
  /** Under public/, so the card never loads another site's images. */
  avatar: string;
  name: string;
  handle: string;
  bio: string;
  stats: ProfileStat[];
  /** A quieter line under the bio when there are no counts to show. */
  meta?: string;
}

export const profiles: Record<string, Profile> = {
  github: {
    avatar: "/profiles/github.jpg",
    name: "Anurag Pradhan",
    handle: "@4nur4g",
    bio: "Full-stack engineer · Go, TypeScript, infra",
    stats: [
      { value: "4", label: "Repositories" },
      { value: "2", label: "Followers" },
    ],
  },
  linkedin: {
    avatar: "/profiles/x.jpg",
    name: "Anurag Pradhan",
    handle: "in/anurag-pradhan",
    bio: "Full-stack engineer in Bengaluru. Go and TypeScript, and the infrastructure between them.",
    stats: [],
    meta: "Software Engineer at Clueso · Bengaluru",
  },
  x: {
    avatar: "/profiles/x.jpg",
    name: "Anurag Pradhan",
    handle: "@apesgreentree",
    bio: "Observer, Deep Generalist, Software Engineer",
    stats: [
      { value: "224", label: "Posts" },
      { value: "48", label: "Followers" },
    ],
  },
};
