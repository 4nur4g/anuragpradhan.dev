// The Journey section of /about renders this; edit here, not in the page.
//
// Not the resume: this is the story in your own words, and it can hold what a
// resume leaves out (the move from biotech, side projects, the homelab, this
// site). Roles appear in both files on purpose; resume.ts says what you
// shipped, this says what the time was like. Newest first.

export type Kind = "role" | "project" | "education" | "milestone";

export interface Entry {
  /** Shown as written: "2026", "Jun 2025", "2016 – 2020". */
  when: string;
  kind: Kind;
  title: string;
  /** One or two short paragraphs. */
  text: string[];
  /** Standalone links under the text: a post, a repo, the company. */
  links?: { label: string; href: string }[];
  /** Shown only by the dev server, never in a build. For an entry that still
   *  has TODOs in it. */
  draft?: boolean;
}

export const journey = {
  // DRAFT — edit freely.
  intro:
    "How I got here, roughly in order: the jobs, the detours, and the things I built on the side.",

  // DRAFT COPY below, written from resume.ts for you to rewrite in your own voice.
  entries: [
    {
      when: "Oct 2026",
      kind: "milestone",
      title: "Started this site",
      text: [
        "Astro in front, a small Go API behind it, Postgres and R2 for posts, all deployed to Railway from TypeScript with Alchemy. Built mostly to have a place to write things down.",
      ],
    },
    {
      when: "2026",
      kind: "project",
      title: "A homelab on apes.fyi",
      text: [
        "A Mac mini at home running my own apps on my own domain: a media server, a file server, and whatever I'm trying out that month. Every app has two doors. The private one goes over Tailscale, with Caddy in front and real certificates issued through Cloudflare's DNS; the public one is a Cloudflare Tunnel, opened only for what's worth sharing.",
        "It's where networking stopped being abstract for me: DNS records, reverse proxies, how a certificate actually gets issued. And when something that used to work suddenly breaks, it's usually two programs fighting over the same port.",
      ],
    },
    {
      when: "Nov 2025",
      kind: "role",
      title: "Clueso",
      text: [
        "Joined a small, flat team building an AI platform that turns screen recordings into product videos and guides. Small enough that I work everywhere: the Python backend, the React frontend, a Go socket server, the Chrome extension, and the infrastructure under all of it.",
        "The work I'm proudest of started as the answer I gave in my interview: rebuilding how the guide editor saves, from whole-document writes to small patches with the server as the authority. We moved about 379,000 guides over in one night. The week after taught me more than the build: 34 fixes in eight days, and a retro whose lessons I keep: check that every reader of the data agrees before you ship, and don't let a long-lived branch quietly drop other people's work.",
        "Before that I built our real-time layer from scratch, a Go WebSocket service and a code generator so others could add streams without touching Go. Lately it's been making new projects open in seconds instead of a minute and a half, and queueing the browsers our AI agents drive.",
      ],
      links: [{ label: "clueso.io", href: "https://clueso.io" }],
    },
    {
      when: "Jun 2025",
      kind: "role",
      title: "Edgro",
      text: [
        "Five months at an NBFC as a full-stack developer, owning delivery end to end: the customer journey dashboard, the loan management integration, and the auth, messaging and observability underneath them.",
      ],
    },
    {
      when: "Jul 2023",
      kind: "role",
      title: "Policybazaar",
      text: [
        "Two years on a large product team: Node and Go services, React and React Native apps, a WhatsApp platform for 10,000+ customers, and my first real taste of security work, closing IDOR holes and building API key management.",
        "Late on, I built an assistant platform on LLMs with LangGraph, which is where I started paying attention to AI tooling.",
        "Along the way I picked up the Rising Star award, Employee of the Quarter, and an Innovator award.",
      ],
    },
    {
      when: "Oct 2022",
      kind: "role",
      title: "Fantiger",
      text: [
        "My first engineering job, at a Web3 music startup: APIs and cron jobs in Node, a Next.js app with 100K+ users, and an Android app in Kotlin that I shipped from scratch.",
      ],
    },
    {
      when: "2020 – 2022",
      kind: "milestone",
      title: "Preparing for the UPSC Civil Services",
      text: [
        "Two years studying for India's civil services exam, which means studying almost everything: history, geography, the economy, the constitution, ethics, international relations, and how a society actually works.",
        "I came out of it a deep generalist outside tech. Software is me trying to become one inside it.",
      ],
    },
    {
      when: "2016 – 2020",
      kind: "education",
      title: "B.Tech in Biotechnology, IIT Roorkee",
      text: [
        // TODO: a line about what you did there besides the degree.
        "Four years of biotechnology at IIT Roorkee.",
      ],
    },
  ] satisfies Entry[] as Entry[],
};
