// Resume content. /work renders it (and the homepage uses `links`); edit here,
// not in the pages. Then run `pnpm resume:pdf` to refresh public/resume.pdf.

export interface Bullet {
  /** Bolded lead-in phrase, read as the bullet's headline. */
  lead?: string;
  text: string;
}

export interface Role {
  title: string;
  org: string;
  /** Short context after the org name, e.g. what the company does. */
  orgNote?: string;
  start: string;
  end: string;
  location: string;
  bullets: Bullet[];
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
  tagline: "Transforming ideas into impactful, cutting-edge full-stack applications.",
  links: [
    { label: "email", href: "mailto:anuragp936@gmail.com", print: "anuragp936@gmail.com" },
    { label: "github", href: "https://github.com/4nur4g", print: "github.com/4nur4g" },
    { label: "linkedin", href: "https://www.linkedin.com/in/anurag-pradhan", print: "linkedin.com/in/anurag-pradhan" },
    { label: "x", href: "https://x.com/apesgreentree", print: "x.com/apesgreentree" },
  ],

  experience: [
    {
      title: "Full Stack Developer",
      org: "Edgro",
      orgNote: "a non-banking financial company (NBFC)",
      start: "Jun 2025",
      end: "Present",
      location: "Bengaluru, India",
      bullets: [
        {
          lead: "Drove key initiatives",
          text: "including the Customer Journey Dashboard, Loan Management System (LMS) integration, authentication and communications workflows, and telemetry/observability systems.",
        },
        {
          lead: "Led end-to-end delivery",
          text: "across backend, frontend, and DevOps, keeping the product infrastructure scalable and cohesive.",
        },
        {
          lead: "Built Edgro as a product engineer,",
          text: "contributing across the full stack with a tech-agnostic, ownership-driven approach.",
        },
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
          lead: "Led full-stack development",
          text: "with Node.js, Express, Go, Gin, SQL, MongoDB, React, Next.js, and React Native — reducing development time by 30%, accelerating feature rollouts, and cutting response times by 46% (900 ms → 500 ms).",
        },
        {
          lead: "Delivered high-impact features",
          text: "including a full-stack SV/RM WhatsApp app, RM Access Control (+33% revenue), Communication Preferences, PBP Inspection, Renewals, Tasks, and a Productivity Tracker, increasing user engagement by 44%.",
        },
        {
          lead: "Fortified security:",
          text: "eliminated IDOR vulnerabilities to prevent 99.9% of unauthorized data access, and engineered an API key management system to curb credential misuse.",
        },
        {
          lead: "Developed an AI assistant platform,",
          text: "using LLMs, LangGraph, and LangChain to architect conversational AI agents.",
        },
        { lead: "Earned the Rising Star Award", text: "for outstanding performance." },
      ],
    },
    {
      title: "Full Stack Developer",
      org: "Fantiger",
      orgNote: "a Web 3.0 music NFT startup",
      start: "Oct 2022",
      end: "Mar 2023",
      location: "Noida, India",
      bullets: [
        {
          text: "Developed features for Fantiger's Next.js/React web app (100K+ users), cutting release cycles by 32%. Built an Android app in Kotlin (10K+ downloads in 4 months), growing the mobile user base by 60%.",
        },
        {
          lead: "Boosted data reporting efficiency by 56%",
          text: "with complex MongoDB queries (900 ms → 400 ms), and built REST APIs and cron jobs in Node.js/Express serving 50K+ monthly requests at 99.9% uptime.",
        },
        {
          lead: "Launched high-impact features",
          text: "— music token dashboard, candlestick charts, artist page, Android authentication — growing user interaction by 44%.",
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
          lead: "Engineered a full-stack WhatsApp chat platform",
          text: "handling 10,000+ concurrent customers and 100+ support managers on a single official WhatsApp number, reducing latency by 61% and raising customer satisfaction ratings by 33%.",
        },
        {
          lead: "Split it into microservices",
          text: "— backend servers, socket server, room worker, message worker, and frontend — increasing scalability by 56% and improving maintainability.",
        },
        {
          lead: "Containerized each service",
          text: "with Docker and orchestrated them with Docker Compose, halving deployment time.",
        },
      ],
    },
    {
      name: "2048",
      url: "https://github.com/4nur4g/2048-Game-Anurag-Exponent",
      stack: ["React", "Vite", "Material UI"],
      bullets: [
        {
          lead: "Built the 2048 game",
          text: "with React, Vite, and Material UI, with grid-size options, reset/replay, and colour-coded feedback. Deployed on GitHub Pages.",
        },
        {
          lead: "Optimized the move logic",
          text: "with a two-pointer algorithm, cutting computational overhead by 70% for smoother gameplay.",
        },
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
