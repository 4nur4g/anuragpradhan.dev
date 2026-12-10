package curation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

// These run against a real Postgres (storetest.Postgres): the rules live
// in the store's transactions as much as here.

type countPurges struct{ n int }

func (c *countPurges) Tags(context.Context, ...string) error { c.n++; return nil }

type fixture struct {
	st     *store.Store
	svc    *Service
	purges *countPurges
}

func setup(t *testing.T) *fixture {
	t.Helper()
	st := storetest.Postgres(t, "curation")
	p := &countPurges{}
	return &fixture{st: st, svc: &Service{Store: st, Purge: p}, purges: p}
}

var ctx = context.Background()

func day(offset int) *time.Time {
	d := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, offset)
	return &d
}

// post saves a post: live (published yesterday), "draft", or "scheduled".
func (f *fixture) post(t *testing.T, slug, state string, tags ...string) {
	t.Helper()
	p := store.Post{Slug: slug, Title: "Title of " + slug, R2Key: "k", Status: "published", PublishedAt: day(-1), Tags: tags}
	switch state {
	case "draft":
		p.Status = "draft"
	case "scheduled":
		p.PublishedAt = day(30)
	}
	if _, err := f.st.Save(ctx, p, store.AnyRevision); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) revision(t *testing.T, slug string) int {
	t.Helper()
	p, err := f.st.GetAny(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	return p.Revision
}

func isInvalid(err error, want string) bool {
	var inv *InvalidError
	return errors.As(err, &inv) && strings.Contains(err.Error(), want)
}

func partSlugs(parts []store.Part) string {
	var out []string
	for _, p := range parts {
		out = append(out, p.Slug)
	}
	return strings.Join(out, ",")
}

func TestTagList(t *testing.T) {
	f := setup(t)
	f.post(t, "one", "live", "go", "old")
	f.post(t, "two", "draft", "go")

	list, err := f.svc.Tags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if list.Revision != 1 || len(list.Tags) != 0 || len(list.Unlisted) != 2 {
		t.Fatalf("empty list = %+v", list)
	}

	if _, err := f.svc.SaveTag(ctx, "Go Lang", TagInput{Label: "Go"}, 1); !isInvalid(err, "lowercase") {
		t.Errorf("bad slug: %v", err)
	}
	if _, err := f.svc.SaveTag(ctx, "go", TagInput{Label: "  "}, 1); !isInvalid(err, "label") {
		t.Errorf("no label: %v", err)
	}
	ch, err := f.svc.SaveTag(ctx, "go", TagInput{Label: " Go ", Description: "The language."}, 1)
	if err != nil || ch.Revision != 2 {
		t.Fatalf("save tag: %+v %v", ch, err)
	}
	if _, err := f.svc.SaveTag(ctx, "rust", TagInput{Label: "Rust"}, 1); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale list revision: %v", err)
	}
	if _, err := f.svc.SaveTag(ctx, "go", TagInput{Label: "Golang"}, 2); err != nil {
		t.Fatal(err)
	}
	if f.purges.n != 2 {
		t.Errorf("purges = %d, want one per change", f.purges.n)
	}

	list, _ = f.svc.Tags(ctx)
	if list.Revision != 3 || len(list.Tags) != 1 || list.Tags[0].Label != "Golang" || list.Tags[0].Posts != 2 || list.Tags[0].Published != 1 {
		t.Errorf("list = %+v", list)
	}
	if len(list.Unlisted) != 1 || list.Unlisted[0] != (store.UnlistedTag{Slug: "old", Posts: 1}) {
		t.Errorf("unlisted = %+v", list.Unlisted)
	}

	// Delete: refused while used, then fine.
	if _, err := f.svc.DeleteTag(ctx, "go", 3); !isInvalid(err, "2 posts") {
		t.Errorf("deleting a used tag: %v", err)
	}
	f.svc.SaveTag(ctx, "unused", TagInput{Label: "Unused"}, 3)
	if _, err := f.svc.DeleteTag(ctx, "unused", 3); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale delete: %v", err)
	}
	if _, err := f.svc.DeleteTag(ctx, "missing", 4); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleting a missing tag: %v", err)
	}
	if ch, err := f.svc.DeleteTag(ctx, "unused", 4); err != nil || ch.Revision != 5 {
		t.Errorf("delete: %+v %v", ch, err)
	}
}

func TestMergeBumpsRevisions(t *testing.T) {
	f := setup(t)
	f.post(t, "both", "live", "concurrency", "realtime")
	f.post(t, "one", "draft", "concurrency", "go")
	f.post(t, "other", "live", "go")
	f.svc.SaveTag(ctx, "concurrency", TagInput{Label: "Concurrency"}, 1)
	f.svc.SaveTag(ctx, "realtime", TagInput{Label: "Real-time"}, 2)
	before := map[string]int{"both": f.revision(t, "both"), "one": f.revision(t, "one"), "other": f.revision(t, "other")}

	if _, err := f.svc.MergeTag(ctx, "concurrency", "concurrency", 3, "web"); !isInvalid(err, "itself") {
		t.Errorf("merge into itself: %v", err)
	}
	if _, err := f.svc.MergeTag(ctx, "concurrency", "nope", 3, "web"); !isInvalid(err, "no tag") {
		t.Errorf("merge into a tag not on the list: %v", err)
	}
	if _, err := f.svc.MergeTag(ctx, "concurrency", "realtime", 2, "web"); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale merge: %v", err)
	}
	m, err := f.svc.MergeTag(ctx, "concurrency", "realtime", 3, "mcp")
	if err != nil {
		t.Fatal(err)
	}
	if m.Revision != 4 || len(m.Posts) != 2 || m.Posts[0].Slug != "both" || m.Posts[0].Revision != before["both"]+1 {
		t.Errorf("merged = %+v", m)
	}
	both, _ := f.st.GetAny(ctx, "both")
	one, _ := f.st.GetAny(ctx, "one")
	if strings.Join(both.Tags, ",") != "realtime" || strings.Join(one.Tags, ",") != "realtime,go" || one.EditedVia != "mcp" {
		t.Errorf("after merge: both %v, one %v via %s", both.Tags, one.Tags, one.EditedVia)
	}
	if f.revision(t, "other") != before["other"] {
		t.Error("a post without the tag moved on a revision")
	}
	// An editor open on a merged post can't save the old tag back.
	if _, err := f.st.Save(ctx, store.Post{Slug: "one", Title: "x", R2Key: "k", Status: "draft", Tags: []string{"concurrency"}}, before["one"]); !errors.Is(err, store.ErrConflict) {
		t.Errorf("saving over a merged post: %v", err)
	}
	list, _ := f.svc.Tags(ctx)
	if len(list.Tags) != 1 || list.Tags[0].Slug != "realtime" {
		t.Errorf("tags after merge: %+v", list.Tags)
	}
}

func TestRetagIsAllOrNone(t *testing.T) {
	f := setup(t)
	f.post(t, "a", "live", "legacy")
	f.post(t, "b", "live")
	f.svc.SaveTag(ctx, "go", TagInput{Label: "Go"}, 1)
	ra, rb := f.revision(t, "a"), f.revision(t, "b")

	// One stale post refuses the whole change.
	_, err := f.svc.SetPostTags(ctx, []store.TagChange{{Slug: "a", Revision: ra, Tags: []string{"go"}}, {Slug: "b", Revision: rb + 5, Tags: []string{"go"}}}, "web")
	if !errors.Is(err, store.ErrConflict) || !strings.Contains(err.Error(), "b changed") {
		t.Errorf("stale retag: %v", err)
	}
	if a, _ := f.st.GetAny(ctx, "a"); a.Revision != ra || strings.Join(a.Tags, ",") != "legacy" {
		t.Errorf("a half-applied retag changed a: %+v", a)
	}
	// A tag that isn't listed is refused, one a post already carries isn't.
	_, err = f.svc.SetPostTags(ctx, []store.TagChange{{Slug: "b", Revision: rb, Tags: []string{"legacy"}}}, "web")
	if !isInvalid(err, `"legacy" not on the tag list`) || !strings.Contains(err.Error(), "(go)") {
		t.Errorf("unknown tag: %v", err)
	}
	if _, err := f.svc.SetPostTags(ctx, []store.TagChange{{Slug: "a", Revision: ra}, {Slug: "a", Revision: ra}}, "web"); !isInvalid(err, "twice") {
		t.Errorf("repeated post: %v", err)
	}
	if _, err := f.svc.SetPostTags(ctx, []store.TagChange{{Slug: "ghost", Revision: 1}}, "web"); !isInvalid(err, "no post") {
		t.Errorf("missing post: %v", err)
	}

	purges := f.purges.n
	out, err := f.svc.SetPostTags(ctx, []store.TagChange{
		{Slug: "a", Revision: ra, Tags: []string{"legacy", " go ", "go"}},
		{Slug: "b", Revision: rb, Tags: nil},
	}, "web")
	if err != nil {
		t.Fatal(err)
	}
	if out.Posts[0] != (store.PostRevision{Slug: "a", Revision: ra + 1}) || out.Posts[1] != (store.PostRevision{Slug: "b", Revision: rb}) {
		t.Errorf("revisions = %+v (an unchanged post keeps its own)", out.Posts)
	}
	if a, _ := f.st.GetAny(ctx, "a"); strings.Join(a.Tags, ",") != "legacy,go" || a.EditedVia != "web" {
		t.Errorf("a = %v via %s", a.Tags, a.EditedVia)
	}
	if f.purges.n != purges+1 {
		t.Errorf("a bulk retag purged %d times, want once", f.purges.n-purges)
	}
}

type memBucket map[string][]byte

func (b memBucket) Put(_ context.Context, key, _ string, body []byte) error {
	b[key] = body
	return nil
}
func (b memBucket) Exists(_ context.Context, key string) (bool, error) {
	_, ok := b[key]
	return ok, nil
}
func (b memBucket) Get(_ context.Context, key string) ([]byte, error) {
	v, ok := b[key]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return v, nil
}

// Every save path goes through publishing.Publisher.Save, so this is the
// rule for the editor, MCP and the CLI alike (their own tests cover the
// message reaching each).
func TestSavingAPostKeepsToTheTagList(t *testing.T) {
	f := setup(t)
	pub := &publishing.Publisher{Bucket: memBucket{}, Store: f.st}
	save := func(tags ...string) error {
		_, err := pub.Save(ctx, publishing.Draft{
			Meta: frontmatter.Meta{Slug: "file-post", Title: "From a file", Status: "draft", Tags: tags},
			Body: []byte("Hi.\n"),
		}, store.AnyRevision, "cli")
		return err
	}
	// No list yet: anything goes, so deploying this changes nothing.
	if err := save("anything", "legacy"); err != nil {
		t.Fatalf("with no tag list: %v", err)
	}
	f.svc.SaveTag(ctx, "go", TagInput{Label: "Go"}, 1)
	var inv *publishing.InvalidError
	if err := save("go", "new-thing"); !errors.As(err, &inv) || !strings.Contains(err.Error(), `"new-thing" not on the tag list`) {
		t.Errorf("unknown tag from a file: %v", err)
	}
	if err := save("go", "legacy"); err != nil {
		t.Errorf("a tag the post already carries: %v", err)
	}
	// The save before dropped "anything", so it can't come back.
	if err := save("go", "anything"); err == nil || !strings.Contains(err.Error(), `"anything"`) {
		t.Errorf("a tag the post no longer carries: %v", err)
	}
}

func TestSeriesOnePerPost(t *testing.T) {
	f := setup(t)
	for _, s := range []string{"p1", "p2", "p3", "p4"} {
		f.post(t, s, "live")
	}
	in := SeriesInput{Title: "Patches", Posts: []string{"p1", "p2"}}
	if _, err := f.svc.SaveSeries(ctx, "patches", SeriesInput{Title: ""}, 0); !isInvalid(err, "title") {
		t.Errorf("no title: %v", err)
	}
	if _, err := f.svc.SaveSeries(ctx, "patches", SeriesInput{Title: "x", Posts: []string{"p1", "p1"}}, 0); !isInvalid(err, "twice") {
		t.Errorf("repeated part: %v", err)
	}
	if _, err := f.svc.SaveSeries(ctx, "patches", SeriesInput{Title: "x", Posts: []string{"ghost"}}, 0); !isInvalid(err, `no post "ghost"`) {
		t.Errorf("missing post: %v", err)
	}
	ch, err := f.svc.SaveSeries(ctx, "patches", in, 0)
	if err != nil || ch.Revision != 1 {
		t.Fatalf("create: %+v %v", ch, err)
	}
	if _, err := f.svc.SaveSeries(ctx, "patches", in, 0); !errors.Is(err, store.ErrConflict) {
		t.Errorf("creating twice: %v", err)
	}

	// p2 can't also be in another series, unless it's moved.
	other := SeriesInput{Title: "Other", Position: 1, Posts: []string{"p3", "p2"}}
	if _, err := f.svc.SaveSeries(ctx, "other", other, 0); !isInvalid(err, "p2 is part 2 of patches") {
		t.Errorf("a post in two series: %v", err)
	}
	if _, err := f.svc.GetSeries(ctx, "other"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a refused create left a series behind: %v", err)
	}
	other.Move = true
	if _, err := f.svc.SaveSeries(ctx, "other", other, 0); err != nil {
		t.Fatal(err)
	}
	patches, _ := f.svc.GetSeries(ctx, "patches")
	if partSlugs(patches.Parts) != "p1" || patches.Revision != 2 {
		t.Errorf("patches after the move: %s at revision %d, want p1 at 2", partSlugs(patches.Parts), patches.Revision)
	}

	// Replacing is atomic: a refused replace leaves the series as it was.
	if _, err := f.svc.SaveSeries(ctx, "patches", SeriesInput{Title: "Changed", Posts: []string{"p4", "p3"}}, 2); !isInvalid(err, "p3 is part 1 of other") {
		t.Errorf("replace with a taken post: %v", err)
	}
	if p, _ := f.svc.GetSeries(ctx, "patches"); p.Title != "Patches" || partSlugs(p.Parts) != "p1" || p.Revision != 2 {
		t.Errorf("after a refused replace: %+v", p)
	}
	if _, err := f.svc.SaveSeries(ctx, "patches", in, 1); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale replace: %v", err)
	}
	if _, err := f.svc.SaveSeries(ctx, "patches", SeriesInput{Title: "Patches", Posts: []string{"p4", "p1"}}, 2); err != nil {
		t.Fatal(err)
	}
	all, _ := f.svc.Series(ctx)
	if len(all) != 2 || all[0].Slug != "patches" || partSlugs(all[0].Parts) != "p4,p1" || all[0].Parts[1].Part != 2 || partSlugs(all[1].Parts) != "p3,p2" {
		t.Errorf("all series = %+v", all)
	}

	// Deleting removes the grouping only.
	if _, err := f.svc.DeleteSeries(ctx, "other", 9); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale delete: %v", err)
	}
	if _, err := f.svc.DeleteSeries(ctx, "other", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.GetAny(ctx, "p3"); err != nil {
		t.Errorf("deleting a series deleted its post: %v", err)
	}
	if _, err := f.svc.DeleteSeries(ctx, "other", 1); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleting twice: %v", err)
	}
}

func TestSetPostSeries(t *testing.T) {
	f := setup(t)
	for _, s := range []string{"a", "b", "c", "d"} {
		f.post(t, s, "live")
	}
	f.svc.SaveSeries(ctx, "one", SeriesInput{Title: "One", Posts: []string{"a", "b"}}, 0)
	f.svc.SaveSeries(ctx, "two", SeriesInput{Title: "Two", Posts: []string{"c"}}, 0)

	// Add at the end, then at the start.
	pl, err := f.svc.SetPostSeries(ctx, "d", "one", 0, 1)
	if err != nil || *pl.Place != (store.Place{Series: "one", Title: "One", Part: 3, Of: 3, Revision: 2}) {
		t.Fatalf("append: %+v %v", pl.Place, err)
	}
	if _, err := f.svc.SetPostSeries(ctx, "d", "one", 1, 1); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale: %v", err)
	}
	if _, err := f.svc.SetPostSeries(ctx, "d", "one", 5, 2); !isInvalid(err, "from 1 to 3") {
		t.Errorf("part out of range: %v", err)
	}
	if _, err := f.svc.SetPostSeries(ctx, "d", "nope", 0, 1); !isInvalid(err, "no series") {
		t.Errorf("missing series: %v", err)
	}
	if _, err := f.svc.SetPostSeries(ctx, "ghost", "one", 0, 2); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("missing post: %v", err)
	}
	if _, err := f.svc.SetPostSeries(ctx, "d", "one", 1, 2); err != nil {
		t.Fatal(err)
	}
	if s, _ := f.svc.GetSeries(ctx, "one"); partSlugs(s.Parts) != "d,a,b" {
		t.Errorf("one = %s, want d,a,b", partSlugs(s.Parts))
	}

	// Move to another series: the one it leaves closes the gap.
	pl, err = f.svc.SetPostSeries(ctx, "a", "two", 0, 1)
	if err != nil || pl.Place.Part != 2 || pl.Place.Of != 2 {
		t.Fatalf("move: %+v %v", pl.Place, err)
	}
	one, _ := f.svc.GetSeries(ctx, "one")
	if partSlugs(one.Parts) != "d,b" || one.Parts[1].Part != 2 || one.Revision != 4 {
		t.Errorf("one after the move: %s, revision %d", partSlugs(one.Parts), one.Revision)
	}

	// Take it out: the revision is the series it leaves.
	if _, err := f.svc.SetPostSeries(ctx, "a", "", 0, 1); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale removal: %v", err)
	}
	pl, err = f.svc.SetPostSeries(ctx, "a", "", 0, 2)
	if err != nil || pl.Place != nil {
		t.Fatalf("remove: %+v %v", pl, err)
	}
	places, _ := f.svc.Places(ctx)
	if _, ok := places["a"]; ok || places["b"].Part != 2 || places["b"].Prev.Slug != "d" || places["b"].Next != nil {
		t.Errorf("places = %+v", places)
	}
}

func TestCascadeOnPostDelete(t *testing.T) {
	f := setup(t)
	for _, s := range []string{"a", "b", "c"} {
		f.post(t, s, "live")
	}
	f.svc.SaveSeries(ctx, "s", SeriesInput{Title: "S", Posts: []string{"a", "b", "c"}}, 0)
	f.svc.SetStartHere(ctx, []string{"b", "a"}, 1)
	storetest.Exec(t, "curation", `DELETE FROM posts WHERE slug = 'b'`)

	s, err := f.svc.GetSeries(ctx, "s")
	if err != nil || partSlugs(s.Parts) != "a,c" {
		t.Errorf("series after deleting a post: %s %v", partSlugs(s.Parts), err)
	}
	// The gap the delete left doesn't stop the next change.
	if _, err := f.svc.SetPostSeries(ctx, "a", "s", 0, s.Revision); err != nil {
		t.Errorf("change after a delete: %v", err)
	}
	sh, _ := f.svc.StartHere(ctx)
	if partSlugs(sh.Posts) != "a" {
		t.Errorf("start here after deleting a post: %s", partSlugs(sh.Posts))
	}
}

func TestStartHere(t *testing.T) {
	f := setup(t)
	for _, s := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		f.post(t, s, "live")
	}
	if _, err := f.svc.SetStartHere(ctx, nil, 1); !isInvalid(err, "1 to 6") {
		t.Errorf("empty: %v", err)
	}
	if _, err := f.svc.SetStartHere(ctx, []string{"a", "b", "c", "d", "e", "f", "g"}, 1); !isInvalid(err, "not 7") {
		t.Errorf("seven: %v", err)
	}
	if _, err := f.svc.SetStartHere(ctx, []string{"a", "a"}, 1); !isInvalid(err, "twice") {
		t.Errorf("repeated: %v", err)
	}
	if _, err := f.svc.SetStartHere(ctx, []string{"a", "ghost"}, 1); !isInvalid(err, "ghost") {
		t.Errorf("missing post: %v", err)
	}
	ch, err := f.svc.SetStartHere(ctx, []string{"c", "a", "b", "d"}, 1)
	if err != nil || ch.Revision != 2 || ch.Warning != "" {
		t.Fatalf("four: %+v %v", ch, err)
	}
	ch, err = f.svc.SetStartHere(ctx, []string{"c", "a", "b", "d", "e", "f"}, 2)
	if err != nil || !strings.Contains(ch.Warning, "4 or 5") {
		t.Errorf("six: %+v %v", ch, err)
	}
	if _, err := f.svc.SetStartHere(ctx, []string{"a"}, 2); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale: %v", err)
	}
	sh, _ := f.svc.StartHere(ctx)
	if partSlugs(sh.Posts) != "c,a,b,d,e,f" || sh.Revision != 3 || sh.Posts[0].Part != 1 {
		t.Errorf("start here = %s at %d", partSlugs(sh.Posts), sh.Revision)
	}
}

// Readers see only posts on the site: drafts and scheduled posts are
// left out everywhere, and series renumbered around them.
func TestPublicHidesDraftsAndScheduled(t *testing.T) {
	f := setup(t)
	f.post(t, "intro", "live", "go")
	f.post(t, "wip", "draft", "go", "rust")
	f.post(t, "later", "scheduled", "rust")
	f.post(t, "outro", "live", "go")
	f.post(t, "alone", "draft")
	f.svc.SaveTag(ctx, "go", TagInput{Label: "Go"}, 1)
	f.svc.SaveTag(ctx, "rust", TagInput{Label: "Rust"}, 2)
	f.svc.SaveSeries(ctx, "s", SeriesInput{Title: "S", Posts: []string{"intro", "wip", "later", "outro"}}, 0)
	f.svc.SaveSeries(ctx, "hidden", SeriesInput{Title: "Hidden", Position: 1, Posts: []string{"alone"}}, 0)
	f.svc.SetStartHere(ctx, []string{"wip", "outro", "later", "intro"}, 1)

	home, err := f.svc.Home(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var sh []string
	for _, p := range home.StartHere {
		sh = append(sh, p.Slug)
	}
	if strings.Join(sh, ",") != "outro,intro" {
		t.Errorf("start here = %v", sh)
	}
	if len(home.Series) != 1 || home.Series[0] != (SeriesSummary{Slug: "s", Title: "S", Count: 2}) {
		t.Errorf("home series = %+v", home.Series)
	}

	s, err := f.svc.PublicSeries(ctx, "s")
	if err != nil || partSlugs(s.Parts) != "intro,outro" || s.Parts[1].Part != 2 {
		t.Errorf("series = %+v %v", s.Parts, err)
	}
	if _, err := f.svc.PublicSeries(ctx, "hidden"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a series with nothing live: %v", err)
	}
	pl, ok, err := f.svc.PublicPlace(ctx, "outro")
	if err != nil || !ok || pl.Part != 2 || pl.Of != 2 || pl.Prev.Slug != "intro" || pl.Next != nil {
		t.Errorf("outro's place = %+v %v %v", pl, ok, err)
	}
	if _, ok, _ := f.svc.PublicPlace(ctx, "wip"); ok {
		t.Error("a draft has a public place")
	}

	tags, _ := f.svc.PublicTags(ctx)
	if len(tags) != 1 || tags[0].Slug != "go" || tags[0].Published != 2 {
		t.Errorf("public tags = %+v (rust is only on a draft and a scheduled post)", tags)
	}
	tag, posts, err := f.svc.PublicTag(ctx, "go")
	if err != nil || tag.Label != "Go" || len(posts) != 2 || slices.ContainsFunc(posts, func(p store.Post) bool { return p.Slug == "wip" }) {
		t.Errorf("tag go = %+v %v %v", tag, posts, err)
	}
	if _, _, err := f.svc.PublicTag(ctx, "rust"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a tag with nothing live: %v", err)
	}
}
