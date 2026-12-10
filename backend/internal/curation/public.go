package curation

import (
	"context"
	"slices"

	"anuragpradhan.dev/backend/internal/store"
)

// What readers see: only posts on the site (published, and their date has
// arrived). A draft or scheduled post is left out everywhere, and a series
// is renumbered around it, so readers never see a gap.

// SeriesSummary is a series as the homepage lists it.
type SeriesSummary struct {
	Slug, Title, Description string
	Count                    int // its parts on the site
}

// Home is what the homepage shows beside the post list.
type Home struct {
	StartHere []store.Post
	Series    []SeriesSummary // only series with a part on the site
}

// Home returns the Start here posts on the site, and the series that have
// any, in homepage order.
func (s *Service) Home(ctx context.Context) (Home, error) {
	sh, err := s.Store.GetStartHere(ctx)
	if err != nil {
		return Home{}, err
	}
	all, err := s.Store.ListSeries(ctx)
	if err != nil {
		return Home{}, err
	}
	out := Home{StartHere: []store.Post{}, Series: []SeriesSummary{}}
	for _, p := range sh.Posts {
		if p.Live {
			out.StartHere = append(out.StartHere, p.Post)
		}
	}
	for _, sr := range all {
		if n := len(live(sr).Parts); n > 0 {
			out.Series = append(out.Series, SeriesSummary{Slug: sr.Slug, Title: sr.Title, Description: sr.Description, Count: n})
		}
	}
	return out, nil
}

// live is a series as readers see it: only its parts on the site,
// numbered from 1 without gaps.
func live(sr store.Series) store.Series {
	parts := []store.Part{}
	for _, p := range sr.Parts {
		if p.Live {
			p.Part = len(parts) + 1
			parts = append(parts, p)
		}
	}
	sr.Parts = parts
	return sr
}

// PublicSeries returns a series as readers see it. store.ErrNotFound if it
// doesn't exist or has no part on the site yet.
func (s *Service) PublicSeries(ctx context.Context, slug string) (store.Series, error) {
	sr, err := s.Store.GetSeries(ctx, slug)
	if err != nil {
		return store.Series{}, err
	}
	sr = live(sr)
	if len(sr.Parts) == 0 {
		return store.Series{}, store.ErrNotFound
	}
	return sr, nil
}

// PublicPlace returns where a post on the site stands in its series as
// readers see it; ok is false if it's in none.
func (s *Service) PublicPlace(ctx context.Context, post string) (Place, bool, error) {
	all, err := s.Store.ListSeries(ctx)
	if err != nil {
		return Place{}, false, err
	}
	for _, sr := range all {
		if p, ok := places(live(sr))[post]; ok {
			return p, true, nil
		}
	}
	return Place{}, false, nil
}

// PublicTags returns the tags on any post on the site, by label, with how
// many posts each is on.
func (s *Service) PublicTags(ctx context.Context) ([]store.Tag, error) {
	list, err := s.Store.ListTags(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list.Tags, func(t store.Tag) bool { return t.Published == 0 }), nil
}

// PublicTag returns a tag and its posts on the site, newest first.
// store.ErrNotFound if it isn't on the list or on no post on the site.
func (s *Service) PublicTag(ctx context.Context, slug string) (store.Tag, []store.Post, error) {
	tags, err := s.PublicTags(ctx)
	if err != nil {
		return store.Tag{}, nil, err
	}
	i := slices.IndexFunc(tags, func(t store.Tag) bool { return t.Slug == slug })
	if i < 0 {
		return store.Tag{}, nil, store.ErrNotFound
	}
	posts, err := s.Store.ListPublished(ctx)
	if err != nil {
		return store.Tag{}, nil, err
	}
	posts = slices.DeleteFunc(posts, func(p store.Post) bool { return !slices.Contains(p.Tags, slug) })
	return tags[i], posts, nil
}
