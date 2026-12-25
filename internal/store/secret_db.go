package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit/db"
)

// secretUserFK is the foreign key from a secret to its user, as the
// migrations name it.
const secretUserFK = "fk_secrets_user"

// violatesSecretUserFK reports whether err is the database refusing a row
// whose user does not exist: a violation of secretUserFK, and of no other
// foreign key.
func violatesSecretUserFK(err error) bool {
	// MySQL's ER_NO_REFERENCED_ROW_2 names the constraint only in its message.
	if me := (*mysql.MySQLError)(nil); errors.As(err, &me) {
		return me.Number == 1452 && strings.Contains(me.Message, "CONSTRAINT `"+secretUserFK+"` ")
	}
	// PostgreSQL's foreign_key_violation names it in a field of its own.
	if pe := (*pgconn.PgError)(nil); errors.As(err, &pe) {
		return pe.Code == "23503" && pe.ConstraintName == secretUserFK
	}
	return false
}

// secretRow is a row of the secrets table.
type secretRow struct {
	ID         uint64 `gorm:"primaryKey"`
	UserID     uint64
	Name       string
	SigningKey string
}

func (secretRow) TableName() string { return "secrets" }

func (r secretRow) secret() model.Secret {
	return model.Secret{ID: strconv.FormatUint(r.ID, 10), UserID: strconv.FormatUint(r.UserID, 10), Name: r.Name}
}

// SecretDBStore is the SecretStore over the database, MySQL or PostgreSQL alike. It runs its statements on
// the connection tx.Conn gives, in the caller's transaction if there is
// one. Database errors come back as in UserDBStore.
type SecretDBStore struct {
	tx *db.TxManager
}

func NewSecretDBStore(tx *db.TxManager) *SecretDBStore { return &SecretDBStore{tx: tx} }

func (s *SecretDBStore) List(ctx context.Context, limit, offset int) ([]model.Secret, int, error) {
	rows, total, err := listPage[secretRow](s.tx.Conn(ctx), limit, offset)
	if err != nil {
		return nil, 0, dbError(ctx, err, "list secrets")
	}
	secrets := make([]model.Secret, len(rows))
	for i, r := range rows {
		secrets[i] = r.secret()
	}
	return secrets, total, nil
}

func (s *SecretDBStore) Get(ctx context.Context, id string) (model.Secret, error) {
	key, ok := parseID(id)
	if !ok {
		return model.Secret{}, errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	var r secretRow
	err := s.tx.Conn(ctx).Take(&r, key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Secret{}, errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	if err != nil {
		return model.Secret{}, dbError(ctx, err, "get secret "+id)
	}
	return r.secret(), nil
}

func (s *SecretDBStore) Create(ctx context.Context, userID, name string) (model.Secret, error) {
	owner, ok := parseID(userID)
	if !ok {
		return model.Secret{}, errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	r := secretRow{UserID: owner, Name: name, SigningKey: newSigningKey()}
	if err := s.tx.Conn(ctx).Create(&r).Error; err != nil {
		// The user's row is gone: deleted, maybe, since the caller checked.
		if violatesSecretUserFK(err) {
			return model.Secret{}, errcode.ErrUserNotFound.Wrap(err, "user "+userID)
		}
		return model.Secret{}, dbError(ctx, err, "create secret")
	}
	created := r.secret()
	created.Key = r.SigningKey // shown once, at creation
	return created, nil
}

// newSigningKey returns a new random signing key: 32 bytes, in hex.
func newSigningKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails; see crypto/rand.Read
	return hex.EncodeToString(b)
}

// SigningKey returns the user and signing key of the secret with id, or
// errcode.ErrSecretNotFound when there is none, it has expired by now or it has no
// key.
func (s *SecretDBStore) SigningKey(ctx context.Context, id string, now time.Time) (userID, key string, err error) {
	pk, ok := parseID(id)
	if !ok {
		return "", "", errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	var r secretRow
	err = s.tx.Conn(ctx).Where("signing_key <> '' AND (expires_at IS NULL OR expires_at > ?)", now).Take(&r, pk).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", "", errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	if err != nil {
		return "", "", dbError(ctx, err, "get signing key of secret "+id)
	}
	return strconv.FormatUint(r.UserID, 10), r.SigningKey, nil
}

func (s *SecretDBStore) Rename(ctx context.Context, id, name string) error {
	key, ok := parseID(id)
	if !ok {
		return errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	conn := s.tx.Conn(ctx)
	res := conn.Model(&secretRow{ID: key}).Update("name", name)
	if res.Error != nil {
		return dbError(ctx, res.Error, "rename secret "+id)
	}
	if res.RowsAffected > 0 {
		return nil
	}
	// Zero rows affected: a missing row, or an unchanged one.
	err := conn.Select("id").Take(&secretRow{}, key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	if err != nil {
		return dbError(ctx, err, "rename secret "+id)
	}
	return nil
}

func (s *SecretDBStore) Delete(ctx context.Context, id string) error {
	key, ok := parseID(id)
	if !ok {
		return errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	res := s.tx.Conn(ctx).Delete(&secretRow{}, key)
	if res.Error != nil {
		return dbError(ctx, res.Error, "delete secret "+id)
	}
	if res.RowsAffected == 0 {
		return errcode.ErrSecretNotFound.Wrap(nil, "secret "+id)
	}
	return nil
}

func (s *SecretDBStore) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	res := s.tx.Conn(ctx).Where("expires_at <= ?", now).Delete(&secretRow{})
	if res.Error != nil {
		return 0, dbError(ctx, res.Error, "delete expired secrets")
	}
	return res.RowsAffected, nil
}
