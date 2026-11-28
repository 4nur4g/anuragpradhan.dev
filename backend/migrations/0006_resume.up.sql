-- The resume, editable from the site (frontend /admin/resume) and the MCP
-- server. Its shape is schema/resume.schema.json; internal/resume validates
-- every write against it, so both columns below hold only valid resumes.
--
-- One working draft, saved as often as the editor likes and never public,
-- and the versions published from it. Readers see the newest version.

CREATE TABLE resume_draft (
    id                 INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),  -- only ever one row
    data               JSONB NOT NULL,
    -- Optimistic lock, as posts.revision: every save sends the revision it
    -- loaded, and only the first of two saves from the same one lands.
    revision           INT  NOT NULL DEFAULT 1,
    -- The draft revision last published. revision > published_revision
    -- means the draft has changes readers can't see yet.
    published_revision INT  NOT NULL DEFAULT 0,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    edited_via         TEXT NOT NULL DEFAULT 'web'
                       CHECK (edited_via IN ('seed', 'web', 'mcp'))
);

CREATE TABLE resume_versions (
    version          INT PRIMARY KEY,  -- 1, 2, 3, … in publish order
    data             JSONB NOT NULL,
    published_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_via    TEXT NOT NULL CHECK (published_via IN ('seed', 'web', 'mcp')),
    -- This version printed to PDF: its bucket key (content-hashed, so it
    -- never changes once written), how the print went, and its page count.
    -- 'none' until something prints it.
    pdf_key          TEXT NOT NULL DEFAULT '',
    pdf_status       TEXT NOT NULL DEFAULT 'none'
                     CHECK (pdf_status IN ('none', 'pending', 'ready', 'failed')),
    pdf_error        TEXT NOT NULL DEFAULT '',
    pdf_pages        INT  NOT NULL DEFAULT 0,
    pdf_generated_at TIMESTAMPTZ
);

-- Seeded with the resume as it was in frontend/src/lib/resume.ts, so the
-- site looks the same the moment this runs.
INSERT INTO resume_draft (data, revision, published_revision, edited_via)
VALUES ($resume$
{
  "schema_version": 1,
  "name": "Anurag Pradhan",
  "site": "https://anuragpradhan.dev",
  "tagline": "Full-stack engineer in Bengaluru. Go and TypeScript, and the infrastructure between them.",
  "links": [
    {
      "label": "email",
      "name": "Email",
      "href": "mailto:anuragp936@gmail.com",
      "print": "anuragp936@gmail.com"
    },
    {
      "label": "github",
      "name": "GitHub",
      "href": "https://github.com/4nur4g",
      "print": "github.com/4nur4g"
    },
    {
      "label": "linkedin",
      "name": "LinkedIn",
      "href": "https://www.linkedin.com/in/anurag-pradhan",
      "print": "linkedin.com/in/anurag-pradhan"
    },
    {
      "label": "x",
      "name": "X",
      "href": "https://x.com/apesgreentree",
      "print": "x.com/apesgreentree"
    }
  ],
  "layout": {
    "main": [
      "experience"
    ],
    "side": [
      "education",
      "skills",
      "projects"
    ],
    "screen": [
      "education",
      "experience",
      "projects",
      "skills"
    ]
  },
  "experience": [
    {
      "title": "Software Engineer",
      "org": "Clueso",
      "org_note": "AI platform for product videos and guides",
      "start": "Nov 2025",
      "end": "Present",
      "location": "Bengaluru, India",
      "bullets": [
        {
          "lead": "Led the rebuild of the guide editor's storage engine,",
          "text": "from whole-document saves to server-authoritative patches; migrated ~379k guides in one night with no data lost."
        },
        {
          "text": "Built the real-time layer from scratch: a Go WebSocket service on Redis Streams, plus a codegen CLI (one proto → Python, TypeScript, Go) so others add streams without touching Go."
        },
        {
          "text": "Cut project creation from a 77–90 s wait to seconds by replacing four duplicated pipelines with one streaming stage graph. Reviewed 200+ PRs."
        }
      ]
    },
    {
      "title": "Full Stack Developer",
      "org": "Edgro",
      "org_note": "Non-banking financial company (NBFC)",
      "start": "Jun 2025",
      "end": "Oct 2025",
      "location": "Bengaluru, India",
      "bullets": [
        {
          "lead": "Built the Customer Journey Dashboard and the loan management integration,",
          "text": "plus the auth, messaging, and observability systems behind them."
        },
        {
          "text": "Owned delivery end to end across backend, frontend, and DevOps."
        }
      ]
    },
    {
      "title": "Full Stack Developer",
      "org": "Policybazaar",
      "start": "Jul 2023",
      "end": "Jun 2025",
      "location": "Gurugram, India",
      "bullets": [
        {
          "lead": "Cut API response times by 46% (900 ms → 500 ms)",
          "text": "and development time by 30%, across Node.js/Express, Go/Gin, SQL, MongoDB, React, Next.js, and React Native."
        },
        {
          "text": "Shipped a WhatsApp app for sales managers, RM Access Control (+33% revenue), Renewals, Tasks, and a Productivity Tracker, raising engagement by 44%."
        },
        {
          "text": "Eliminated IDOR vulnerabilities, preventing 99.9% of unauthorized data access, and built an API key management system to curb credential misuse."
        },
        {
          "text": "Built an AI assistant platform on LLMs with LangGraph and LangChain. Won Rising Star, Employee of the Quarter, and Innovator awards."
        }
      ]
    },
    {
      "title": "Full Stack Developer",
      "org": "Fantiger",
      "org_note": "Web 3.0 music NFT startup",
      "start": "Oct 2022",
      "end": "Mar 2023",
      "location": "Noida, India",
      "bullets": [
        {
          "lead": "Made data reporting 56% faster",
          "text": "by rewriting MongoDB queries (900 ms → 400 ms), and built REST APIs and cron jobs in Node.js/Express serving 50K+ monthly requests at 99.9% uptime."
        },
        {
          "text": "Shipped features for the Next.js/React web app (100K+ users), cutting release cycles by 32%, and built the Android app in Kotlin (10K+ downloads in 4 months), growing the mobile user base by 60%."
        }
      ]
    }
  ],
  "projects": [
    {
      "name": "WhatsApp chat platform",
      "stack": [
        "Go",
        "WebSockets",
        "Kafka",
        "Node/Express",
        "React",
        "Docker Compose"
      ],
      "bullets": [
        {
          "lead": "Serves 10,000+ concurrent customers",
          "text": "and 100+ support managers on one official WhatsApp number; latency fell 61% and customer satisfaction ratings rose 33%."
        },
        {
          "text": "Split into microservices (backend servers, socket server, room worker, message worker, and frontend), improving scalability by 56% and keeping each part maintainable."
        },
        {
          "text": "Each service runs in Docker, orchestrated with Docker Compose, which halved deployment time."
        }
      ]
    },
    {
      "name": "2048",
      "url": "https://github.com/4nur4g/2048-Game-Anurag-Exponent",
      "stack": [
        "React",
        "Vite",
        "Material UI"
      ],
      "bullets": [
        {
          "lead": "A two-pointer move algorithm",
          "text": "cut computational overhead by 70% for smoother play."
        },
        {
          "text": "Grid-size options, reset and replay, and colour-coded feedback. Deployed on GitHub Pages."
        }
      ]
    }
  ],
  "skills": [
    {
      "area": "Languages",
      "items": "JavaScript, TypeScript, Go, Python"
    },
    {
      "area": "Backend",
      "items": "Node/Express, Go/Gin, FastAPI, REST, gRPC"
    },
    {
      "area": "Frontend",
      "items": "React, Redux, Next.js, React Native"
    },
    {
      "area": "Databases",
      "items": "Postgres, MySQL, MSSQL, MongoDB, Redis"
    },
    {
      "area": "Messaging",
      "items": "Kafka, RabbitMQ, Amazon SQS"
    },
    {
      "area": "DevOps",
      "items": "Docker, Kubernetes, AWS, Prometheus, Grafana, LGTM stack"
    },
    {
      "area": "AI / ML",
      "items": "LLMs, LangChain, LangGraph, Chroma"
    },
    {
      "area": "Testing",
      "items": "TDD, BDD, Vitest, Pytest, Playwright"
    },
    {
      "area": "Foundations",
      "items": "Data structures & algorithms, system design"
    }
  ],
  "education": [
    {
      "degree": "B.Tech, Biotechnology",
      "school": "IIT Roorkee",
      "start": "Jul 2016",
      "end": "Apr 2020",
      "location": "Roorkee, India"
    }
  ]
}
$resume$, 1, 1, 'seed');

INSERT INTO resume_versions (version, data, published_via)
SELECT 1, data, 'seed' FROM resume_draft;
