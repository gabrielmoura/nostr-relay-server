package db

import (
	"context"
	"fmt"
	"strings"
)

func isHex64(value string) bool {
	if len(value) != 64 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func buildAdminProfileSearchQuery(base string, query string) (string, []any) {
	query = strings.TrimSpace(query)
	if query == "" {
		return base, []any{}
	}
	if isHex64(query) {
		return base + `
WHERE public_key = $1`, []any{strings.ToLower(query)}
	}
	needle := "%" + query + "%"
	return base + `
WHERE public_key ILIKE $1 OR name ILIKE $1 OR display_name ILIKE $1 OR nip05 ILIKE $1`, []any{needle}
}

// HasPublicKeyActivity reports whether a pubkey has any recorded events or ban
// history in the relay even when no kind-0 profile row exists.
func (q *Queries) HasPublicKeyActivity(ctx context.Context, pubkey string) (bool, error) {
	var exists bool
	err := q.db.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM event WHERE pubkey = $1)
    OR EXISTS (
        SELECT 1
        FROM banned_users b
        JOIN profiles p ON p.id = b.user_id
        WHERE p.public_key = $1
    )`, pubkey).Scan(&exists)
	return exists, err
}

func (q *Queries) SearchProfiles(ctx context.Context, query string, limit int, offset int) ([]Profile, int64, error) {
	countQuery, countArgs := buildAdminProfileSearchQuery(`SELECT COUNT(*) FROM profiles`, query)
	var total int64
	if err := q.db.QueryRow(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQuery, listArgs := buildAdminProfileSearchQuery(searchProfilesBase, query)
	listArgs = append(listArgs, limit, offset)
	listQuery += fmt.Sprintf(" ORDER BY COALESCE(display_name, name, public_key), public_key LIMIT $%d OFFSET $%d", len(listArgs)-1, len(listArgs))

	rows, err := q.db.Query(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	profiles := make([]Profile, 0, limit)
	for rows.Next() {
		profile, scanErr := scanProfile(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		profiles = append(profiles, profile)
	}

	return profiles, total, rows.Err()
}
