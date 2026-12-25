package store

import (
	"context"
	"errors"
	"strconv"

	"gorm.io/gorm"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit/db"
)

// userRow is a row of the users table.
type userRow struct {
	ID           uint64 `gorm:"primaryKey"`
	Name         string
	PasswordHash string // a bcrypt hash; "" when the user has no password
}

func (userRow) TableName() string { return "users" }

func (r userRow) user() model.User { return model.User{ID: strconv.FormatUint(r.ID, 10), Name: r.Name} }

// UserDBStore is the UserStore over the database, MySQL or PostgreSQL
// alike. It runs its statements on the connection tx.Conn gives, in the
// caller's transaction if there is one. Database errors come back as
// errx.ErrDatabase wrapping the cause (see dbError): the cause reaches the
// log, never the response.
type UserDBStore struct {
	tx *db.TxManager
}

func NewUserDBStore(tx *db.TxManager) *UserDBStore { return &UserDBStore{tx: tx} }

func (s *UserDBStore) List(ctx context.Context) ([]model.User, error) {
	var rows []userRow
	if err := s.tx.Conn(ctx).Order("id").Find(&rows).Error; err != nil {
		return nil, dbError(ctx, err, "list users")
	}
	users := make([]model.User, len(rows))
	for i, r := range rows {
		users[i] = r.user()
	}
	return users, nil
}

func (s *UserDBStore) Get(ctx context.Context, id string) (model.User, error) {
	key, ok := parseID(id)
	if !ok {
		return model.User{}, errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	var r userRow
	err := s.tx.Conn(ctx).Take(&r, key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	if err != nil {
		return model.User{}, dbError(ctx, err, "get user "+id)
	}
	return r.user(), nil
}

func (s *UserDBStore) NameTaken(ctx context.Context, name string) (bool, error) {
	var rows []userRow
	if err := s.tx.Conn(ctx).Where("name = ?", name).Limit(1).Find(&rows).Error; err != nil {
		return false, dbError(ctx, err, "look up a user name")
	}
	return len(rows) > 0, nil
}

func (s *UserDBStore) Create(ctx context.Context, name string) (model.User, error) {
	r := userRow{Name: name}
	if err := s.tx.Conn(ctx).Create(&r).Error; err != nil {
		return model.User{}, dbError(ctx, err, "create user")
	}
	return r.user(), nil
}

func (s *UserDBStore) Update(ctx context.Context, u model.User) error {
	key, ok := parseID(u.ID)
	if !ok {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+u.ID)
	}
	conn := s.tx.Conn(ctx)
	res := conn.Model(&userRow{ID: key}).Update("name", u.Name)
	if res.Error != nil {
		return dbError(ctx, res.Error, "update user "+u.ID)
	}
	if res.RowsAffected > 0 {
		return nil
	}
	// MySQL reports zero rows affected both for a missing row and for an
	// unchanged one (PostgreSQL counts the unchanged one): tell them apart.
	err := conn.Select("id").Take(&userRow{}, key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+u.ID)
	}
	if err != nil {
		return dbError(ctx, err, "update user "+u.ID)
	}
	return nil
}

func (s *UserDBStore) Delete(ctx context.Context, id string) error {
	key, ok := parseID(id)
	if !ok {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	res := s.tx.Conn(ctx).Delete(&userRow{}, key)
	if res.Error != nil {
		return dbError(ctx, res.Error, "delete user "+id)
	}
	if res.RowsAffected == 0 {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	return nil
}

func (s *UserDBStore) SetPasswordHash(ctx context.Context, userID, hash string) error {
	key, ok := parseID(userID)
	if !ok {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	conn := s.tx.Conn(ctx)
	res := conn.Model(&userRow{ID: key}).Update("password_hash", hash)
	if res.Error != nil {
		return dbError(ctx, res.Error, "set password of user "+userID)
	}
	if res.RowsAffected > 0 {
		return nil
	}
	// As in Update: zero rows also for an unchanged row on MySQL.
	err := conn.Select("id").Take(&userRow{}, key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	if err != nil {
		return dbError(ctx, err, "set password of user "+userID)
	}
	return nil
}

func (s *UserDBStore) PasswordHash(ctx context.Context, userID string) (string, error) {
	key, ok := parseID(userID)
	if !ok {
		return "", errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	var r userRow
	err := s.tx.Conn(ctx).Select("password_hash").Take(&r, key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	if err != nil {
		return "", dbError(ctx, err, "get password of user "+userID)
	}
	return r.PasswordHash, nil
}
