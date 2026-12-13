# Content licence

The code in this repository is MIT-licensed ([`LICENSE`](./LICENSE)). The writing and images
are not, with one exception: the sample content in [`seed/`](./seed/).

**Posts, post images, diagrams and resume content are © Anurag Pradhan, all rights reserved.**
They are not covered by the MIT licence, wherever they live:

- the site's database and its R2 buckets, and the pages served from them;
- `posts/` in this repository, including the sample post `posts/hello-world.md` and everything
  under `posts/images/`;
- the resume: the content seeded by `backend/migrations/0006_resume.up.sql`,
  `frontend/public/resume-fallback.pdf`, and the text of the journey entries in
  `frontend/src/lib/journey.ts` (its types and code are MIT);
- the private post backup repository.

You're welcome to quote a short passage, with a link back to the post on
[anuragpradhan.dev](https://anuragpradhan.dev). For anything else, such as republishing a post or
reusing an image or diagram, ask first.

**The exception: `seed/`.** The made-up posts, images, drawings and curation in [`seed/`](./seed/)
were written for this repository as sample data for local development. They're under the MIT
licence, like the code: copy, change and reuse them freely. Once seeded into a local database
they're still the same MIT sample content, though the resume beside them (from migration `0006`)
is not.

Forking the code is fine; replace this content with your own before you publish your fork.
