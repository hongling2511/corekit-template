package store

import (
	"context"
	"fmt"
	"strconv"

	"gorm.io/gorm"

	"github.com/hongling2511/corekit/errx"
)

// parseID turns a user or secret ID into its key. An ID that is not one, or not in
// the form the store gives out ("01" for "1"), names no row.
func parseID(id string) (uint64, bool) {
	key, err := strconv.ParseUint(id, 10, 64)
	return key, err == nil && key > 0 && strconv.FormatUint(key, 10) == id
}

// listPage returns up to limit rows of R's table in the order of their IDs,
// after the first offset, and how many rows the table has. The two are read
// one after the other: rows added or deleted in between can show in one only.
func listPage[R any](conn *gorm.DB, limit, offset int) (rows []R, total int, err error) {
	var count int64
	if err := conn.Model(new(R)).Count(&count).Error; err != nil {
		return nil, 0, err
	}
	err = conn.Order("id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, int(count), err
}

// dbError classifies a failed database call. When the call ended because
// the caller's context did (the request's deadline passed or its client
// left), that error goes up unchanged, so the response says so (a timeout
// answers 504 100008); any other failure is errx.ErrDatabase, whose cause
// reaches the log, never the response.
func dbError(ctx context.Context, err error, detail string) error {
	// gorm's write transaction reports the context error with %v, joined to
	// the rollback's, so errors.Is cannot find it: a call that failed once
	// the context was done is put down to the context.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w (%v)", detail, ctxErr, err)
	}
	return errx.ErrDatabase.Wrap(err, detail)
}
