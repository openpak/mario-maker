package store

import "context"

func (s *Store) IsFavourite(ctx context.Context, account, game, id string) (bool, error) {
	var found bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM favourites WHERE account_id=$1 AND game=$2 AND course_id=$3)`, account, game, id).Scan(&found)
	return found, err
}

func (s *Store) SetFavourite(ctx context.Context, account, game, id string, add bool) error {
	if !add {
		_, err := s.pool.Exec(ctx, `DELETE FROM favourites WHERE account_id=$1 AND game=$2 AND course_id=$3`, account, game, id)
		return err
	}
	var visible bool
	err := s.pool.QueryRow(ctx, `WITH visible AS (
 SELECT game,course_id FROM courses WHERE game=$2 AND course_id=$3 AND deleted_at IS NULL AND NOT hidden
 ), saved AS (
 INSERT INTO favourites(account_id,game,course_id) SELECT $1,game,course_id FROM visible ON CONFLICT DO NOTHING
 ) SELECT EXISTS(SELECT FROM visible)`, account, game, id).Scan(&visible)
	if err == nil && !visible {
		return ErrNotFound
	}
	return err
}
