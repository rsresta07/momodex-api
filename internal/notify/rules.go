package notify

import (
	"context"
	"fmt"
	"time"
)

// The kinds of notification. A person can switch each one off.
const (
	KindSpots   = "spots"   // a new spot, to every visitor
	KindReviews = "reviews" // the critic went back to a spot, to those who rated it
	KindRatings = "ratings" // a new rating, to the admin
)

func kindsFor(role string) []string {
	if role == "admin" {
		return []string{KindRatings}
	}
	return []string{KindSpots, KindReviews}
}

// lookBack is how old news may be when a rule first sees it, for example after the server slept.
const lookBack = 24 * time.Hour

// Rules finds what happened lately. Comments stay out of the text: it shows on lock screens.
func (r *Repository) Rules() []Rule {
	return []Rule{{KindSpots, r.newSpots}, {KindReviews, r.newReviews}, {KindRatings, r.newRatings}}
}

type found struct {
	ID     string  `db:"id"`
	UserID string  `db:"user_id"`
	Name   string  `db:"name"`
	Slug   string  `db:"slug"`
	Detail string  `db:"detail"`
	Score  float64 `db:"score"`
}

func (r *Repository) find(ctx context.Context, now time.Time, kind, query string, text func(found) (title, body string)) ([]Candidate, error) {
	var rows []found
	if err := r.db.SelectContext(ctx, &rows, query, now.Add(-lookBack)); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, len(rows))
	for _, f := range rows {
		title, body := text(f)
		out = append(out, Candidate{UserID: f.UserID, Category: kind, Key: kind + ":" + f.ID + ":" + f.UserID,
			Message: Message{Title: title, Body: body, URL: "/spots/" + f.Slug, Tag: kind + ":" + f.Slug}})
	}
	return out, nil
}

func (r *Repository) newSpots(ctx context.Context, now time.Time) ([]Candidate, error) {
	return r.find(ctx, now, KindSpots, `
		SELECT s.id, u.id AS user_id, s.name, s.slug, s.city AS detail, s.official_score AS score
		FROM momo_spots s JOIN users u ON u.role <> 'admin' AND u.created_at < s.created_at
		WHERE s.created_at > $1`,
		func(f found) (string, string) {
			return "New momo spot: " + f.Name, fmt.Sprintf("%s. The critic gave it ★ %.1f", f.Detail, f.Score)
		})
}

// newReviews skips visits logged late: only the newest one changes the score.
func (r *Repository) newReviews(ctx context.Context, now time.Time) ([]Candidate, error) {
	return r.find(ctx, now, KindReviews, `
		SELECT DISTINCT v.id, u.id AS user_id, s.name, s.slug, '' AS detail, v.score
		FROM reviews v JOIN momo_spots s ON s.id = v.spot_id
		JOIN ratings g ON g.spot_id = v.spot_id AND g.created_at < v.created_at
		JOIN users u ON u.id = g.user_id AND u.role <> 'admin'
		WHERE v.created_at > $1 AND NOT EXISTS (
			SELECT 1 FROM reviews n WHERE n.spot_id = v.spot_id AND (n.visited_on, n.created_at) > (v.visited_on, v.created_at))`,
		func(f found) (string, string) {
			return "New score for " + f.Name, fmt.Sprintf("The critic went back and gave it ★ %.1f", f.Score)
		})
}

func (r *Repository) newRatings(ctx context.Context, now time.Time) ([]Candidate, error) {
	return r.find(ctx, now, KindRatings, `
		SELECT g.id, a.id AS user_id, s.name, s.slug, u.username AS detail, g.score
		FROM ratings g JOIN momo_spots s ON s.id = g.spot_id JOIN users u ON u.id = g.user_id
		JOIN users a ON a.role = 'admin' AND a.id <> g.user_id
		WHERE g.created_at > $1`,
		func(f found) (string, string) {
			return "New rating for " + f.Name, fmt.Sprintf("%s gave it ★ %.1f", f.Detail, f.Score)
		})
}
