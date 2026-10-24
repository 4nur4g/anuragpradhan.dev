// Resume content. /resume renders it (and the homepage uses `links`); edit here,
// not in the pages. Then run `pnpm resume:pdf` to refresh public/resume.pdf.

export interface Bullet {
  /** Bolded lead-in phrase, read as the bullet's headline. Use it on one
   *  bullet per entry at most: bold everywhere is bold nowhere. */
  lead?: string;
  text: string;
}

export interface Role {
  title: string;
  org: string;
  /** One line on what the company does, shown under the role. */
  orgNote?: string;
  start: string;
  end: string;
  location: string;
  bullets: Bullet[];
  /** Shown only by the dev server, never in a build or the PDF. For an entry
   *  that still has TODOs in it. */
  draft?: boolean;
}

export interface Project {
  name: string;
  stack: string[];
  /** GitHub repo, shown as a "→ github" link beside the name. */
  url?: string;
  bullets: Bullet[];
}

export interface Link {
  label: string;
  /** Proper name, read out for the homepage's icon-only links. */
  name: string;
  href: string;
  /** What the PDF shows instead of the label. */
  print: string;
}

export interface Education {
  degree: string;
  school: string;
  start: string;
  end: string;
  location: string;
}

export interface Resume {
  name: string;
  /** Where the live version lives; the PDF masthead links here. */
  site: string;
  tagline: string;
  links: Link[];
  experience: Role[];
  projects: Project[];
  /** [area, comma-separated items] */
  skills: [string, string][];
  education: Education[];
}

export const resume: Resume = {
  name: "Anurag Pradhan",
  site: "https://anuragpradhan.dev",
  // DRAFT — edit freely.
  tagline: "Full-stack engineer in Bengaluru. Go and TypeScript, and the infrastructure between them.",
  links: [
    { label: "email", name: "Email", href: "mailto:anuragp936@gmail.com", print: "anuragp936@gmail.com" },
    { label: "github", name: "GitHub", href: "https://github.com/4nur4g", print: "github.com/4nur4g" },
    { label: "linkedin", name: "LinkedIn", href: "https://www.linkedin.com/in/anurag-pradhan", print: "linkedin.com/in/anurag-pradhan" },
    { label: "x", name: "X", href: "https://x.com/apesgreentree", print: "x.com/apesgreentree" },
  ],

  experience: [
    {
      title: "Software Engineer",
      org: "Clueso",
      orgNote: "AI platform for product videos and guides",
      start: "Nov 2025",
      end: "Present",
      location: "Bengaluru, India",
      bullets: [
        {
          lead: "Led the rebuild of the guide editor's storage engine,",
          text: "from whole-document saves to server-authoritative patches; migrated ~379k guides in one night with no data lost.",
        },
        {
          text: "Built the real-time layer from scratch: a Go WebSocket service on Redis Streams, plus a codegen CLI (one proto → Python, TypeScript, Go) so others add streams without touching Go.",
        },
        {
          text: "Cut project creation from a 77–90 s wait to seconds by replacing four duplicated pipelines with one streaming stage graph. Reviewed 200+ PRs.",
        },
      ],
    },
    {
      title: "Full Stack Developer",
      org: "Edgro",
      orgNote: "Non-banking financial company (NBFC)",
      start: "Jun 2025",
      end: "Oct 2025",
      location: "Bengaluru, India",
      bullets: [
        {
          lead: "Built the Customer Journey Dashboard and the loan management integration,",
          text: "plus the auth, messaging, and observability systems behind them.",
        },
        { text: "Owned delivery end to end across backend, frontend, and DevOps." },
      ],
    },
    {
      title: "Full Stack Developer",
      org: "Policybazaar",
      start: "Jul 2023",
      end: "Jun 2025",
      location: "Gurugram, India",
      bullets: [
        {
          lead: "Cut API response times by 46% (900 ms → 500 ms)",
          text: "and development time by 30%, across Node.js/Express, Go/Gin, SQL, MongoDB, React, Next.js, and React Native.",
        },
        {
          text: "Shipped a WhatsApp app for sales managers, RM Access Control (+33% revenue), Renewals, Tasks, and a Productivity Tracker, raising engagement by 44%.",
        },
        {
          text: "Eliminated IDOR vulnerabilities, preventing 99.9% of unauthorized data access, and built an API key management system to curb credential misuse.",
        },
        { text: "Built an AI assistant platform on LLMs with LangGraph and LangChain. Won Rising Star, Employee of the Quarter, and Innovator awards." },
      ],
    },
    {
      title: "Full Stack Developer",
      org: "Fantiger",
      orgNote: "Web 3.0 music NFT startup",
      start: "Oct 2022",
      end: "Mar 2023",
      location: "Noida, India",
      bullets: [
        {
          lead: "Made data reporting 56% faster",
          text: "by rewriting MongoDB queries (900 ms → 400 ms), and built REST APIs and cron jobs in Node.js/Express serving 50K+ monthly requests at 99.9% uptime.",
        },
        {
          text: "Shipped features for the Next.js/React web app (100K+ users), cutting release cycles by 32%, and built the Android app in Kotlin (10K+ downloads in 4 months), growing the mobile user base by 60%.",
        },
      ],
    },
  ],

  projects: [
    {
      name: "WhatsApp chat platform",
      stack: ["Go", "WebSockets", "Kafka", "Node/Express", "React", "Docker Compose"],
      bullets: [
        {
          lead: "Serves 10,000+ concurrent customers",
          text: "and 100+ support managers on one official WhatsApp number; latency fell 61% and customer satisfaction ratings rose 33%.",
        },
        {
          text: "Split into microservices (backend servers, socket server, room worker, message worker, and frontend), improving scalability by 56% and keeping each part maintainable.",
        },
        { text: "Each service runs in Docker, orchestrated with Docker Compose, which halved deployment time." },
      ],
    },
    {
      name: "2048",
      url: "https://github.com/4nur4g/2048-Game-Anurag-Exponent",
      stack: ["React", "Vite", "Material UI"],
      bullets: [
        {
          lead: "A two-pointer move algorithm",
          text: "cut computational overhead by 70% for smoother play.",
        },
        { text: "Grid-size options, reset and replay, and colour-coded feedback. Deployed on GitHub Pages." },
      ],
    },
  ],

  skills: [
    ["Languages", "JavaScript, TypeScript, Go, Python"],
    ["Backend", "Node/Express, Go/Gin, FastAPI, REST, gRPC"],
    ["Frontend", "React, Redux, Next.js, React Native"],
    ["Databases", "Postgres, MySQL, MSSQL, MongoDB, Redis"],
    ["Messaging", "Kafka, RabbitMQ, Amazon SQS"],
    ["DevOps", "Docker, Kubernetes, AWS, Prometheus, Grafana, LGTM stack"],
    ["AI / ML", "LLMs, LangChain, LangGraph, Chroma"],
    ["Testing", "TDD, BDD, Vitest, Pytest, Playwright"],
    ["Foundations", "Data structures & algorithms, system design"],
  ],

  education: [
    {
      degree: "B.Tech, Biotechnology",
      school: "IIT Roorkee",
      start: "Jul 2016",
      end: "Apr 2020",
      location: "Roorkee, India",
    },
  ],
};
