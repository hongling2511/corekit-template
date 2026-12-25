package store

import (
	"context"
	"strconv"

	"github.com/hongling2511/corekit-template/internal/errcode"
	"github.com/hongling2511/corekit-template/internal/model"
	"github.com/hongling2511/corekit/db"
)

// authzRuleRow is a row of the authz_rules table: a rule's type and its
// values in v0, v1 and v2, empty past the last.
type authzRuleRow struct {
	ID         uint64 `gorm:"primaryKey"`
	Type       string
	V0, V1, V2 string
}

func (authzRuleRow) TableName() string { return "authz_rules" }

func (r authzRuleRow) rule() model.AuthzRule {
	values := []string{r.V0, r.V1, r.V2}
	for len(values) > 0 && values[len(values)-1] == "" {
		values = values[:len(values)-1]
	}
	return model.AuthzRule{ID: strconv.FormatUint(r.ID, 10), Type: r.Type, Values: values}
}

// AuthzRuleDBStore is the AuthzRuleStore over the database, in the caller's
// transaction if there is one.
type AuthzRuleDBStore struct {
	tx *db.TxManager
}

func NewAuthzRuleDBStore(tx *db.TxManager) *AuthzRuleDBStore { return &AuthzRuleDBStore{tx: tx} }

func (s *AuthzRuleDBStore) All(ctx context.Context) ([]model.AuthzRule, error) {
	var rows []authzRuleRow
	if err := s.tx.Conn(ctx).Order("id").Find(&rows).Error; err != nil {
		return nil, dbError(ctx, err, "list authorization rules")
	}
	rules := make([]model.AuthzRule, len(rows))
	for i, r := range rows {
		rules[i] = r.rule()
	}
	return rules, nil
}

func (s *AuthzRuleDBStore) List(ctx context.Context, limit, offset int) ([]model.AuthzRule, int, error) {
	rows, total, err := listPage[authzRuleRow](s.tx.Conn(ctx), limit, offset)
	if err != nil {
		return nil, 0, dbError(ctx, err, "list authorization rules")
	}
	rules := make([]model.AuthzRule, len(rows))
	for i, r := range rows {
		rules[i] = r.rule()
	}
	return rules, total, nil
}

// Create stores r, whose values are at most three: the table has three columns for them.
func (s *AuthzRuleDBStore) Create(ctx context.Context, r model.AuthzRule) (model.AuthzRule, error) {
	row := authzRuleRow{Type: r.Type}
	for i, field := range []*string{&row.V0, &row.V1, &row.V2} {
		if i < len(r.Values) {
			*field = r.Values[i]
		}
	}
	if err := s.tx.Conn(ctx).Create(&row).Error; err != nil {
		return model.AuthzRule{}, dbError(ctx, err, "create authorization rule")
	}
	return row.rule(), nil
}

func (s *AuthzRuleDBStore) Delete(ctx context.Context, id string) error {
	key, ok := parseID(id)
	if !ok {
		return errcode.ErrAuthzRuleNotFound.Wrap(nil, "rule "+id)
	}
	res := s.tx.Conn(ctx).Delete(&authzRuleRow{}, key)
	if res.Error != nil {
		return dbError(ctx, res.Error, "delete authorization rule "+id)
	}
	if res.RowsAffected == 0 {
		return errcode.ErrAuthzRuleNotFound.Wrap(nil, "rule "+id)
	}
	return nil
}
