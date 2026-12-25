// Package job holds the functions of the scheduled jobs; bootstrap gives
// them their names and cron expressions.
package job

import (
	"context"
	"log/slog"
	"time"
)

// ExpiredSecrets deletes the secrets past their expiry.
type ExpiredSecrets interface {
	// DeleteExpired deletes every secret that expires at or before now and
	// returns how many it deleted.
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

// CleanupExpiredSecrets is the scheduled cleanup: it deletes the
// expired secrets and logs how many.
func CleanupExpiredSecrets(store ExpiredSecrets) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		n, err := store.DeleteExpired(ctx, time.Now())
		if err != nil {
			return err
		}
		slog.InfoContext(ctx, "expired secrets deleted", "count", n)
		return nil
	}
}
