package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// A moderation hold is independent of upstream deletion. Sync may
// republish a course but cannot undo a moderator's decision.
const reportSchema = `
ALTER TABLE courses ADD COLUMN IF NOT EXISTS hidden boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS course_reports (
 id bigserial PRIMARY KEY,
 game text NOT NULL,course_id text NOT NULL,
 reporter text,reason text NOT NULL,
 created timestamptz NOT NULL DEFAULT now(),
 reviewed boolean NOT NULL DEFAULT false,
 FOREIGN KEY (game,course_id) REFERENCES courses(game,course_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS pending_course_report ON course_reports(game,course_id,reporter) WHERE NOT reviewed;
CREATE TABLE IF NOT EXISTS course_reviews (
 id bigserial PRIMARY KEY,game text NOT NULL,course_id text NOT NULL,
 reviewer text,decision text NOT NULL,created timestamptz NOT NULL DEFAULT now()
);`

type Report struct {
	Game, ID, Name, Reasons string
	Hidden                  bool
	Pending                 int
	LastID                  int64
}
type Review struct {
	Game, ID, Decision, Reviewer string
	Created                      time.Time
}

// ReportCourse locks against a concurrent hide or review. Repeated submissions
// from the same player leave one pending report.
func (s *Store) ReportCourse(ctx context.Context, game, id, account, reason string) error {
	var visible bool
	err := s.pool.QueryRow(ctx, `WITH visible AS (
 SELECT game,course_id FROM courses WHERE game=$1 AND course_id=$2 AND deleted_at IS NULL AND NOT hidden FOR UPDATE
 ), added AS (
 INSERT INTO course_reports(game,course_id,reporter,reason) SELECT game,course_id,$3,$4 FROM visible ON CONFLICT DO NOTHING
 ) SELECT EXISTS(SELECT FROM visible)`, game, id, account, reason).Scan(&visible)
	if err == nil && !visible {
		return ErrNotFound
	}
	return err
}

func (s *Store) Reports(ctx context.Context, offset int) ([]Report, []Review, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.game,c.course_id,c.name,c.hidden,
 string_agg(DISTINCT r.reason,', ' ORDER BY r.reason) FILTER (WHERE NOT r.reviewed OR c.hidden),
 count(*) FILTER(WHERE NOT r.reviewed),max(r.id)
 FROM courses c JOIN course_reports r USING(game,course_id)
 GROUP BY c.game,c.course_id HAVING c.hidden OR bool_or(NOT r.reviewed)
 ORDER BY c.hidden,max(r.id) LIMIT 51 OFFSET $1`, offset)
	if err != nil {
		return nil, nil, err
	}
	reports, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Report, error) {
		var r Report
		err := row.Scan(&r.Game, &r.ID, &r.Name, &r.Hidden, &r.Reasons, &r.Pending, &r.LastID)
		return r, err
	})
	if err != nil {
		return nil, nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT game,course_id,decision,coalesce(reviewer,'Deleted account'),created FROM course_reviews ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return nil, nil, err
	}
	reviews, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Review])
	return reports, reviews, err
}

// ReviewCourse rejects stale forms, including decisions based on an older
// set of reports. Restoring a listing never resets deleted_at.
func (s *Store) ReviewCourse(ctx context.Context, game, id, account, decision string, last int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var hidden bool
	err = tx.QueryRow(ctx, "SELECT hidden FROM courses WHERE game=$1 AND course_id=$2 FOR UPDATE", game, id).Scan(&hidden)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var latest int64
	var pending bool
	err = tx.QueryRow(ctx, `SELECT coalesce(max(id),0),coalesce(bool_or(NOT reviewed),false) FROM course_reports WHERE game=$1 AND course_id=$2`, game, id).Scan(&latest, &pending)
	if err != nil {
		return err
	}
	valid := hidden && decision == "restore" || !hidden && pending && (decision == "hide" || decision == "dismiss")
	if !valid || latest == 0 || latest != last {
		return ErrNotFound
	}
	if _, err = tx.Exec(ctx, `UPDATE courses SET hidden=$3 WHERE game=$1 AND course_id=$2`, game, id, decision == "hide"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE course_reports SET reviewed=true WHERE game=$1 AND course_id=$2 AND NOT reviewed`, game, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO course_reviews(game,course_id,reviewer,decision) VALUES($1,$2,$3,$4)`, game, id, account, decision); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// VisibleBookmarks excludes held and removed entries from the title's list.
func (s *Store) VisibleBookmarks(ctx context.Context, game string, ids []string) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT course_id FROM courses WHERE game=$1 AND course_id=ANY($2) AND deleted_at IS NULL AND NOT hidden`, game, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		seen[id] = true
	}
	return seen, rows.Err()
}
