package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit-template/internal/store/internal/mysqldb"
	"github.com/hongling2511/corekit/db"
)

// UserDBStore is the UserStore over the database, MySQL or PostgreSQL
// alike, with the queries of queries/<driver>/users.sql. They run in the
// caller's transaction if there is one (see queries). Database errors come
// back as errx.ErrDatabase wrapping the cause (see dbError): the cause
// reaches the log, never the response.
type UserDBStore struct {
	tx *db.TxManager
}

func NewUserDBStore(tx *db.TxManager) *UserDBStore { return &UserDBStore{tx: tx} }

// newUser returns the user with key id.
func newUser(id uint64, name string) model.User {
	return model.User{ID: strconv.FormatUint(id, 10), Name: name}
}

// userNameIndex is the unique index on users' names, ignoring case, as the
// migrations name it.
const userNameIndex = "uq_users_name"

// violatesUserNameIndex reports whether err is the database refusing a name
// another user has: a violation of userNameIndex, and of no other index.
func violatesUserNameIndex(err error) bool {
	// MySQL's ER_DUP_ENTRY names the index only at the end of its message,
	// after the value, which is the caller's.
	if me := (*mysql.MySQLError)(nil); errors.As(err, &me) {
		return me.Number == 1062 && strings.HasSuffix(me.Message, userNameIndex+"'")
	}
	// PostgreSQL's unique_violation names it in a field of its own.
	if pe := (*pgconn.PgError)(nil); errors.As(err, &pe) {
		return pe.Code == "23505" && pe.ConstraintName == userNameIndex
	}
	return false
}

// userWriteError is dbError for a statement that writes a user's name: one
// already taken is errcode.ErrUserNameTaken.
func userWriteError(ctx context.Context, err error, detail string) error {
	if violatesUserNameIndex(err) {
		return errcode.ErrUserNameTaken.Wrap(err, detail)
	}
	return dbError(ctx, err, detail)
}

func (s *UserDBStore) List(ctx context.Context, limit, offset int) ([]model.User, int, error) {
	q := queries(ctx, s.tx)
	// One after the other: rows added or deleted in between can show in one only.
	total, err := q.CountUsers(ctx)
	if err != nil {
		return nil, 0, dbError(ctx, err, "count users")
	}
	rows, err := q.ListUsers(ctx, mysqldb.ListUsersParams{Limit: clamp32(limit), Offset: clamp32(offset)})
	if err != nil {
		return nil, 0, dbError(ctx, err, "list users")
	}
	return convertRows(rows, func(r mysqldb.ListUsersRow) model.User { return newUser(r.ID, r.Name) }), int(total), nil
}

func (s *UserDBStore) Get(ctx context.Context, id string) (model.User, error) {
	key, ok := parseID(id)
	if !ok {
		return model.User{}, errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	r, err := queries(ctx, s.tx).GetUser(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return model.User{}, errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	if err != nil {
		return model.User{}, dbError(ctx, err, "get user "+id)
	}
	return newUser(r.ID, r.Name), nil
}

func (s *UserDBStore) Create(ctx context.Context, name string) (model.User, error) {
	id, err := queries(ctx, s.tx).CreateUser(ctx, name)
	if err != nil {
		return model.User{}, userWriteError(ctx, err, "create user")
	}
	return newUser(uint64(id), name), nil
}

func (s *UserDBStore) Update(ctx context.Context, u model.User) error {
	key, ok := parseID(u.ID)
	if !ok {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+u.ID)
	}
	n, err := queries(ctx, s.tx).UpdateUserName(ctx, mysqldb.UpdateUserNameParams{Name: u.Name, ID: key})
	if err != nil {
		return userWriteError(ctx, err, "update user "+u.ID)
	}
	if n == 0 { // on MySQL too: db counts the rows matched, not those changed
		return errcode.ErrUserNotFound.Wrap(nil, "user "+u.ID)
	}
	return nil
}

func (s *UserDBStore) Delete(ctx context.Context, id string) error {
	key, ok := parseID(id)
	if !ok {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	n, err := queries(ctx, s.tx).DeleteUser(ctx, key)
	if err != nil {
		return dbError(ctx, err, "delete user "+id)
	}
	if n == 0 {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+id)
	}
	return nil
}

func (s *UserDBStore) SetPasswordHash(ctx context.Context, userID, hash string) error {
	key, ok := parseID(userID)
	if !ok {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	n, err := queries(ctx, s.tx).SetUserPasswordHash(ctx, mysqldb.SetUserPasswordHashParams{PasswordHash: hash, ID: key})
	if err != nil {
		return dbError(ctx, err, "set password of user "+userID)
	}
	if n == 0 {
		return errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	return nil
}

func (s *UserDBStore) PasswordHash(ctx context.Context, userID string) (string, error) {
	key, ok := parseID(userID)
	if !ok {
		return "", errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	hash, err := queries(ctx, s.tx).GetUserPasswordHash(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errcode.ErrUserNotFound.Wrap(nil, "user "+userID)
	}
	if err != nil {
		return "", dbError(ctx, err, "get password of user "+userID)
	}
	return hash, nil
}
