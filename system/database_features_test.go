package system

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

func TestQueryBuilderGeneratesDialectAwareJoinAndPaginationSQL(t *testing.T) {
	db := &DB{driverName: "postgres"}
	query := db.Table("users").
		Select("users.id").
		LeftJoin("orders", "users.id", "=", "orders.user_id").
		Where("users.active", true).
		OrderByDirection("users.id", "DESC").
		Limit(10).
		Offset(20)

	statement, args, err := query.selectSQL(false)
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT "users"."id" FROM "users" LEFT JOIN "orders" ON "users"."id" = "orders"."user_id" WHERE "users"."active" = $1 ORDER BY "users"."id" DESC LIMIT 10 OFFSET 20`
	if statement != want || len(args) != 1 || args[0] != true {
		t.Fatalf("unexpected PostgreSQL query: sql=%q args=%v", statement, args)
	}

	countStatement, countArgs, err := query.selectSQL(true)
	if err != nil {
		t.Fatal(err)
	}
	if countStatement != `SELECT COUNT(*) FROM "users" LEFT JOIN "orders" ON "users"."id" = "orders"."user_id" WHERE "users"."active" = $1` ||
		len(countArgs) != 1 {
		t.Fatalf("unexpected count query: sql=%q args=%v", countStatement, countArgs)
	}

	mysql := (&DB{driverName: "mysql"}).Table("users")
	insert, values, err := mysql.insertSQL(map[string]any{"name": "Ada", "email": "ada@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if insert != "INSERT INTO `users` (`email`, `name`) VALUES (?, ?)" ||
		len(values) != 2 || values[0] != "ada@example.test" || values[1] != "Ada" {
		t.Fatalf("unexpected MySQL insert: sql=%q values=%v", insert, values)
	}
}

func TestQueryBuilderRejectsInvalidJoinAndPaginationInputs(t *testing.T) {
	if _, _, err := (&DB{}).Table("users").Join("orders", "users.id", "OR 1=1", "orders.user_id").selectSQL(false); err == nil {
		t.Fatal("unsafe join operators should be rejected")
	}
	for _, test := range []struct {
		page    int
		perPage int
	}{
		{page: 0, perPage: 10},
		{page: 1, perPage: 0},
		{page: 1, perPage: 1001},
	} {
		if _, err := (&QueryBuilder{}).Paginate(test.page, test.perPage); err == nil {
			t.Errorf("Paginate(%d, %d) should fail", test.page, test.perPage)
		}
	}
}

func TestQueryBuilderPaginationExecutesCountAndPageQueries(t *testing.T) {
	state := resetFeatureSQLDriver()
	db := openFeatureTestDB(t, "postgres")
	page, err := db.Table("users").Where("active", true).OrderBy("id").Paginate(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if page.Page != 2 || page.PerPage != 2 || page.Total != 5 || page.TotalPages != 3 || len(page.Rows) != 1 {
		t.Fatalf("unexpected page result: %+v", page)
	}
	statements := state.statements()
	if len(statements) != 2 ||
		!strings.Contains(statements[0], "SELECT COUNT(*)") ||
		strings.Contains(statements[0], "LIMIT") ||
		!strings.Contains(statements[1], "LIMIT 2 OFFSET 2") {
		t.Fatalf("unexpected pagination SQL: %v", statements)
	}
}

func TestQueryBuilderUpdateWhereOffsetsPostgresPlaceholders(t *testing.T) {
	state := resetFeatureSQLDriver()
	db := openFeatureTestDB(t, "postgres")
	affected, err := db.Table("auth_tokens").
		Where("token_hash", "hashed-token").
		WhereNull("used_at").
		UpdateWhere(map[string]any{"purpose": "email_verify"})
	if err != nil {
		t.Fatal(err)
	}
	if affected != 1 {
		t.Fatalf("expected one updated token, got %d", affected)
	}
	statements := state.statements()
	if len(statements) != 1 ||
		statements[0] != `UPDATE "auth_tokens" SET "purpose" = $1 WHERE "token_hash" = $2 AND "used_at" IS NULL` {
		t.Fatalf("unexpected conditional update: %v", statements)
	}
	if _, err := db.Table("auth_tokens").UpdateWhere(map[string]any{"used_at": nil}); err == nil {
		t.Fatal("unconditional UpdateWhere should be rejected")
	}
}

func TestQueryBuilderDeleteWhereRequiresConditionsAndPassesArguments(t *testing.T) {
	state := resetFeatureSQLDriver()
	db := openFeatureTestDB(t, "postgres")
	if _, err := db.Table("user_groups").DeleteWhere(); err == nil {
		t.Fatal("unconditional DeleteWhere should be rejected")
	}
	affected, err := db.Table("user_groups").
		Where("user_id", int64(7)).
		Where("group_id", int64(3)).
		DeleteWhere()
	if err != nil {
		t.Fatal(err)
	}
	if affected != 1 {
		t.Fatalf("expected one deleted row, got %d", affected)
	}
	if statements := state.statements(); len(statements) != 1 ||
		statements[0] != `DELETE FROM "user_groups" WHERE "user_id" = $1 AND "group_id" = $2` {
		t.Fatalf("unexpected conditional delete: %v", statements)
	}
	state.mu.Lock()
	args := append([]driver.NamedValue(nil), state.lastArgs...)
	state.mu.Unlock()
	if len(args) != 2 || args[0].Value != int64(7) || args[1].Value != int64(3) {
		t.Fatalf("unexpected conditional delete arguments: %+v", args)
	}
}

func TestDatabaseTransactionCommitsOrRollsBack(t *testing.T) {
	state := resetFeatureSQLDriver()
	db := openFeatureTestDB(t, "mysql")

	if err := db.Transaction(context.Background(), func(tx *Tx) error {
		_, err := tx.Table("users").Update(1, "id", map[string]any{"name": "Ada"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if state.commits != 1 || state.rollbacks != 0 {
		t.Fatalf("expected transaction commit; commits=%d rollbacks=%d", state.commits, state.rollbacks)
	}

	callbackErr := errors.New("stop transaction")
	if err := db.Transaction(context.Background(), func(*Tx) error {
		return callbackErr
	}); !errors.Is(err, callbackErr) {
		t.Fatalf("expected callback error, got %v", err)
	}
	if state.commits != 1 || state.rollbacks != 1 {
		t.Fatalf("expected rollback after callback error; commits=%d rollbacks=%d", state.commits, state.rollbacks)
	}
	if err := db.Transaction(context.Background(), nil); err == nil {
		t.Fatal("nil transaction callback should fail")
	}
}

func TestBaseModelPersistsChangedEntityFieldsAndHydratesRows(t *testing.T) {
	resetFeatureSQLDriver()
	db := openFeatureTestDB(t, "postgres")
	model := NewBaseModel(db, "users")
	entity := newTestEntity()
	if err := entity.Fill(entity, map[string]any{"name": "Ada"}); err != nil {
		t.Fatal(err)
	}
	id, err := model.Save(entity)
	if err != nil || id != 7 {
		t.Fatalf("Save returned id=%d err=%v", id, err)
	}
	if entity.HasChanges() {
		t.Fatal("successful Save should reset entity change tracking")
	}

	if err := entity.Fill(entity, map[string]any{"name": "Grace"}); err != nil {
		t.Fatal(err)
	}
	affected, err := model.UpdateEntity(id, entity)
	if err != nil || affected != 1 {
		t.Fatalf("UpdateEntity returned affected=%d err=%v", affected, err)
	}
	if entity.HasChanges() {
		t.Fatal("successful UpdateEntity should reset entity change tracking")
	}

	found, err := model.FindInto(id, entity)
	if err != nil || !found || entity.ID != 7 || entity.Name != "Ada" {
		t.Fatalf("FindInto did not hydrate entity: found=%v entity=%+v err=%v", found, entity, err)
	}
	if entity.HasChanges() {
		t.Fatal("FindInto hydration should not mark fields changed")
	}

	var entities []testEntity
	if err := model.FindAllInto(&entities, 10); err != nil {
		t.Fatal(err)
	}
	if len(entities) != 1 || entities[0].ID != 7 || entities[0].Name != "Ada" {
		t.Fatalf("FindAllInto did not hydrate value slice: %+v", entities)
	}
	var entityPointers []*testEntity
	if err := model.FindAllInto(&entityPointers, 10); err != nil {
		t.Fatal(err)
	}
	if len(entityPointers) != 1 || entityPointers[0].Name != "Ada" {
		t.Fatalf("FindAllInto did not hydrate pointer slice: %+v", entityPointers)
	}
}

func TestStructToMapHandlesNilAndSkipsIgnoredFields(t *testing.T) {
	if got := StructToMap(nil); len(got) != 0 {
		t.Fatalf("nil should map to no fields, got %v", got)
	}
	type record struct {
		Visible string `db:"visible"`
		Ignored string `db:"-"`
	}
	got := StructToMap(record{Visible: "yes", Ignored: "no"})
	if len(got) != 1 || got["visible"] != "yes" {
		t.Fatalf("unexpected struct map: %v", got)
	}
}

type featureDriverState struct {
	mu        sync.Mutex
	queries   []string
	lastArgs  []driver.NamedValue
	commits   int
	rollbacks int
}

func (s *featureDriverState) reset() {
	s.mu.Lock()
	s.queries = nil
	s.lastArgs = nil
	s.commits = 0
	s.rollbacks = 0
	s.mu.Unlock()
}

func (s *featureDriverState) addQuery(query string) {
	s.mu.Lock()
	s.queries = append(s.queries, query)
	s.mu.Unlock()
}

func (s *featureDriverState) statements() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.queries...)
}

var featureSQLState = &featureDriverState{}
var registerFeatureDriver sync.Once

func resetFeatureSQLDriver() *featureDriverState {
	registerFeatureDriver.Do(func() {
		sql.Register("goigniter-feature-test", featureSQLDriver{})
	})
	featureSQLState.reset()
	return featureSQLState
}

func openFeatureTestDB(t *testing.T, dialect string) *DB {
	t.Helper()
	pool, err := sql.Open("goigniter-feature-test", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return FromDBWithDriver(pool, dialect)
}

type featureSQLDriver struct{}

func (featureSQLDriver) Open(string) (driver.Conn, error) {
	return featureSQLConn{}, nil
}

type featureSQLConn struct{}

func (featureSQLConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported")
}

func (featureSQLConn) Close() error { return nil }

func (featureSQLConn) Begin() (driver.Tx, error) {
	return featureSQLState.begin(), nil
}

func (featureSQLConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return featureSQLState.begin(), nil
}

func (featureSQLConn) Ping(context.Context) error { return nil }

func (featureSQLConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	featureSQLState.addQuery(query)
	featureSQLState.mu.Lock()
	featureSQLState.lastArgs = append([]driver.NamedValue(nil), args...)
	featureSQLState.mu.Unlock()
	return driver.RowsAffected(1), nil
}

func (featureSQLConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	featureSQLState.addQuery(query)
	if strings.Contains(query, "RETURNING") {
		return &featureSQLRows{
			columns: []string{"id"},
			values:  [][]driver.Value{{int64(7)}},
		}, nil
	}
	if strings.Contains(query, "COUNT(*)") {
		return &featureSQLRows{
			columns: []string{"count"},
			values:  [][]driver.Value{{int64(5)}},
		}, nil
	}
	return &featureSQLRows{
		columns: []string{"id", "name"},
		values:  [][]driver.Value{{int64(7), []byte("Ada")}},
	}, nil
}

func (s *featureDriverState) begin() driver.Tx {
	return featureSQLTx{}
}

type featureSQLTx struct{}

func (featureSQLTx) Commit() error {
	featureSQLState.mu.Lock()
	featureSQLState.commits++
	featureSQLState.mu.Unlock()
	return nil
}

func (featureSQLTx) Rollback() error {
	featureSQLState.mu.Lock()
	featureSQLState.rollbacks++
	featureSQLState.mu.Unlock()
	return nil
}

type featureSQLRows struct {
	columns []string
	values  [][]driver.Value
	index   int
}

func (r *featureSQLRows) Columns() []string { return r.columns }

func (r *featureSQLRows) Close() error { return nil }

func (r *featureSQLRows) Next(destination []driver.Value) error {
	if r.index >= len(r.values) {
		return io.EOF
	}
	copy(destination, r.values[r.index])
	r.index++
	return nil
}
