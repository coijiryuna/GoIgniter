package system

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DB wraps a database/sql connection.
type DB struct {
	sql         *sql.DB
	driverName  string
	tablePrefix string
	observer    *debugRequestStats
}

// DatabaseOptions configures a database pool without coupling the system
// package to a particular configuration file or environment variable format.
type DatabaseOptions struct {
	Driver          string
	DSN             string
	TablePrefix     string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

func DefaultDatabaseOptions(driver, dsn string) DatabaseOptions {
	return DatabaseOptions{
		Driver:          driver,
		DSN:             dsn,
		MaxOpenConns:    10,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
	}
}

func (options DatabaseOptions) validate() error {
	if normalizeDatabaseDriver(options.Driver) == "" || strings.TrimSpace(options.DSN) == "" {
		return errors.New("database driver and DSN are required")
	}
	if options.MaxOpenConns < 1 || options.MaxIdleConns < 0 || options.MaxIdleConns > options.MaxOpenConns {
		return errors.New("database connection pool limits are invalid")
	}
	if options.ConnMaxLifetime <= 0 {
		return errors.New("database connection lifetime must be positive")
	}
	return nil
}

type queryExecutor interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
	Exec(string, ...any) (sql.Result, error)
}

// Tx exposes a transaction-scoped query builder and raw SQL operations.
type Tx struct {
	sql         *sql.Tx
	driverName  string
	tablePrefix string
	observer    *debugRequestStats
}

func (tx *Tx) Table(table string) *QueryBuilder {
	prefixedTable := tx.tablePrefix + table
	builder := &QueryBuilder{
		executor:    tx.sql,
		driverName:  tx.driverName,
		tablePrefix: tx.tablePrefix,
		tableName:   prefixedTable,
		observer:    tx.observer,
	}
	if !validSQLIdentifier(prefixedTable) {
		builder.err = fmt.Errorf("invalid table name %q", table)
	}
	return builder
}

func (tx *Tx) Exec(query string, args ...any) (sql.Result, error) {
	started := time.Now()
	result, err := tx.sql.Exec(query, args...)
	tx.recordQuery(query, started, err)
	return result, err
}

func (tx *Tx) Query(query string, args ...any) (*sql.Rows, error) {
	started := time.Now()
	rows, err := tx.sql.Query(query, args...)
	tx.recordQuery(query, started, err)
	return rows, err
}

func (tx *Tx) recordQuery(_ string, started time.Time, err error) {
	if tx.observer != nil {
		tx.observer.recordQuery(time.Since(started), err)
	}
}

// Transaction runs fn atomically and rolls back if fn returns an error.
func (db *DB) Transaction(ctx context.Context, fn func(*Tx) error) error {
	if fn == nil {
		return fmt.Errorf("transaction callback is required")
	}
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()
	wrapped := &Tx{
		sql:         tx,
		driverName:  db.driverName,
		tablePrefix: db.tablePrefix,
		observer:    db.observer,
	}
	if err := fn(wrapped); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			return errors.Join(err, fmt.Errorf("rollback transaction: %w", rollbackErr))
		}
		return err
	}
	return tx.Commit()
}

// Open opens and verifies a database/sql connection.
func Open(driverName, dataSourceName string) (*DB, error) {
	return OpenWithOptions(databaseOptionsFromEnvironment(driverName, dataSourceName))
}

// OpenWithOptions opens and verifies a database using caller-provided pool settings.
func OpenWithOptions(options DatabaseOptions) (*DB, error) {
	return openWithOptionsContext(context.Background(), options)
}

func openWithOptionsContext(ctx context.Context, options DatabaseOptions) (*DB, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	driverName := normalizeDatabaseDriver(options.Driver)
	db, err := sql.Open(driverName, options.DSN)
	if err != nil {
		return nil, err
	}
	configurePool(db, options)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &DB{
		sql:         db,
		driverName:  driverName,
		tablePrefix: options.TablePrefix,
	}, nil
}

var (
	defaultDBMu      sync.Mutex
	defaultDB        *DB
	defaultDBOptions *DatabaseOptions
)

// ConfigureDefaultDatabase installs options used by DefaultDB and DefaultDBContext.
func ConfigureDefaultDatabase(options DatabaseOptions) error {
	if err := options.validate(); err != nil {
		return err
	}
	options.Driver = normalizeDatabaseDriver(options.Driver)
	defaultDBMu.Lock()
	defer defaultDBMu.Unlock()
	if defaultDB != nil {
		return errors.New("default database is already initialized")
	}
	defaultDBOptions = &options
	return nil
}

// DefaultDB returns the process-wide pooled database connection.
func DefaultDB() (*DB, error) {
	return DefaultDBContext(context.Background())
}

// DefaultDBContext returns the process-wide database connection, respecting ctx during initialization.
func DefaultDBContext(ctx context.Context) (*DB, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	defaultDBMu.Lock()
	defer defaultDBMu.Unlock()
	if defaultDB != nil {
		return defaultDB.WithContext(ctx), nil
	}

	if defaultDBOptions == nil {
		driverName, dataSourceName, err := DatabaseDSN()
		if err != nil {
			return nil, fmt.Errorf("default database is not configured: %w", err)
		}
		options := databaseOptionsFromEnvironment(driverName, dataSourceName)
		defaultDBOptions = &options
	}
	db, err := openWithOptionsContext(ctx, *defaultDBOptions)
	if err != nil {
		return nil, err
	}
	defaultDB = db
	return defaultDB.WithContext(ctx), nil
}

// SetDefaultDB installs a caller-managed database pool, primarily for tests.
func SetDefaultDB(db *DB) {
	defaultDBMu.Lock()
	defaultDB = db
	defaultDBMu.Unlock()
}

func configurePool(db *sql.DB, options DatabaseOptions) {
	db.SetMaxOpenConns(options.MaxOpenConns)
	db.SetMaxIdleConns(options.MaxIdleConns)
	db.SetConnMaxLifetime(options.ConnMaxLifetime)
}

func databaseOptionsFromEnvironment(driverName, dataSourceName string) DatabaseOptions {
	options := DefaultDatabaseOptions(driverName, dataSourceName)
	options.TablePrefix = GetEnv("database.default.DBPrefix", "")
	options.MaxOpenConns = EnvInt(options.MaxOpenConns, "database.default.max_open_conns", "DB_MAX_OPEN_CONNS")
	options.MaxIdleConns = EnvInt(options.MaxIdleConns, "database.default.max_idle_conns", "DB_MAX_IDLE_CONNS")
	options.ConnMaxLifetime = time.Duration(EnvInt(
		int(options.ConnMaxLifetime/time.Second),
		"database.default.conn_max_lifetime_seconds",
		"DB_CONN_MAX_LIFETIME_SECONDS",
	)) * time.Second
	return options
}

// FromDB wraps an existing database/sql connection.
func FromDB(db *sql.DB) *DB {
	return &DB{sql: db, driverName: ""}
}

// FromDBWithDriver wraps an existing database/sql pool with dialect metadata.
func FromDBWithDriver(db *sql.DB, driverName string) *DB {
	return &DB{sql: db, driverName: normalizeDatabaseDriver(driverName)}
}

// WithContext returns a DB handle that records queries in the request's debug
// toolbar when the context belongs to a development request.
func (db *DB) WithContext(ctx context.Context) *DB {
	if db == nil {
		return nil
	}
	scoped := *db
	scoped.observer = nil
	if ctx != nil {
		scoped.observer = debugStatsFromContext(ctx)
	}
	return &scoped
}

func (db *DB) Close() error {
	return db.sql.Close()
}

func (db *DB) PingContext(ctx context.Context) error {
	return db.sql.PingContext(ctx)
}

// Table starts a query builder for a table.
func (db *DB) Table(table string) *QueryBuilder {
	prefixedTable := db.tablePrefix + table
	builder := &QueryBuilder{
		executor:    db.sql,
		driverName:  db.driverName,
		tablePrefix: db.tablePrefix,
		tableName:   prefixedTable,
		observer:    db.observer,
	}
	if !validSQLIdentifier(prefixedTable) {
		builder.err = fmt.Errorf("invalid table name %q", table)
	}
	return builder
}

// QueryBuilder provides a small fluent SQL query API.
type QueryBuilder struct {
	executor       queryExecutor
	driverName     string
	tablePrefix    string
	tableName      string
	observer       *debugRequestStats
	err            error
	selectCols     []string
	joins          []joinClause
	wheres         []string
	args           []any
	order          string
	orderDirection string
	limitValue     int
	offsetValue    int
}

func (q *QueryBuilder) recordQuery(started time.Time, err error) {
	if q.observer != nil {
		q.observer.recordQuery(time.Since(started), err)
	}
}

type joinClause struct {
	kind     string
	table    string
	left     string
	operator string
	right    string
}

func (q *QueryBuilder) Select(columns ...string) *QueryBuilder {
	for _, column := range columns {
		if !validSelectIdentifier(column) {
			q.err = fmt.Errorf("invalid column name %q", column)
		}
	}
	q.selectCols = append(q.selectCols, columns...)
	return q
}

// Where adds an equality condition. Placeholder syntax is ?.
func (q *QueryBuilder) Where(column string, value any) *QueryBuilder {
	if !validSQLIdentifier(column) {
		q.err = fmt.Errorf("invalid column name %q", column)
	}
	placeholder := q.placeholder(len(q.args) + 1)
	q.wheres = append(q.wheres, quoteSQLIdentifier(column, q.driverName)+" = "+placeholder)
	q.args = append(q.args, value)
	return q
}

// WhereNull adds an IS NULL condition to the query.
func (q *QueryBuilder) WhereNull(column string) *QueryBuilder {
	if !validSQLIdentifier(column) {
		q.err = fmt.Errorf("invalid column name %q", column)
	}
	q.wheres = append(q.wheres, quoteSQLIdentifier(column, q.driverName)+" IS NULL")
	return q
}

// Join adds an inner join with a validated comparison.
func (q *QueryBuilder) Join(table, left, operator, right string) *QueryBuilder {
	return q.addJoin("INNER JOIN", table, left, operator, right)
}

// LeftJoin adds a left join with a validated comparison.
func (q *QueryBuilder) LeftJoin(table, left, operator, right string) *QueryBuilder {
	return q.addJoin("LEFT JOIN", table, left, operator, right)
}

func (q *QueryBuilder) addJoin(kind, table, left, operator, right string) *QueryBuilder {
	table = q.tablePrefix + table
	if !validSQLIdentifier(table) || !validSQLIdentifier(left) || !validSQLIdentifier(right) {
		q.err = fmt.Errorf("invalid join identifier")
	}
	switch operator {
	case "=", "!=", "<>", "<", "<=", ">", ">=":
	default:
		q.err = fmt.Errorf("invalid join operator %q", operator)
	}
	q.joins = append(q.joins, joinClause{kind: kind, table: table, left: left, operator: operator, right: right})
	return q
}

func (q *QueryBuilder) OrderBy(column string) *QueryBuilder {
	if !validSQLIdentifier(column) {
		q.err = fmt.Errorf("invalid order column %q", column)
	}
	q.order = column
	return q
}

func (q *QueryBuilder) OrderByDirection(column, direction string) *QueryBuilder {
	q.OrderBy(column)
	direction = strings.ToUpper(strings.TrimSpace(direction))
	if direction != "ASC" && direction != "DESC" {
		q.err = fmt.Errorf("invalid sort direction %q", direction)
		return q
	}
	q.orderDirection = direction
	return q
}

func (q *QueryBuilder) Limit(limit int) *QueryBuilder {
	q.limitValue = limit
	return q
}

func (q *QueryBuilder) Offset(offset int) *QueryBuilder {
	if offset < 0 {
		q.err = fmt.Errorf("offset must not be negative")
		return q
	}
	q.offsetValue = offset
	return q
}

func (q *QueryBuilder) placeholder(index int) string {
	if isPostgres(q.driverName) {
		return fmt.Sprintf("$%d", index)
	}
	return "?"
}

func (q *QueryBuilder) selectSQL(countOnly bool) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	columns := "*"
	if countOnly {
		columns = "COUNT(*)"
	} else if len(q.selectCols) > 0 {
		quoted := make([]string, len(q.selectCols))
		for i, column := range q.selectCols {
			quoted[i] = quoteSelectIdentifier(column, q.driverName)
		}
		columns = strings.Join(quoted, ", ")
	}

	query := fmt.Sprintf("SELECT %s FROM %s", columns, quoteSQLIdentifier(q.tableName, q.driverName))
	for _, join := range q.joins {
		query += fmt.Sprintf(" %s %s ON %s %s %s",
			join.kind,
			quoteSQLIdentifier(join.table, q.driverName),
			quoteSQLIdentifier(join.left, q.driverName),
			join.operator,
			quoteSQLIdentifier(join.right, q.driverName),
		)
	}
	if len(q.wheres) > 0 {
		query += " WHERE " + strings.Join(q.wheres, " AND ")
	}
	if !countOnly && q.order != "" {
		query += " ORDER BY " + quoteSQLIdentifier(q.order, q.driverName)
		if q.orderDirection != "" {
			query += " " + q.orderDirection
		}
	}
	if !countOnly && q.limitValue > 0 {
		query += fmt.Sprintf(" LIMIT %d", q.limitValue)
	}
	if !countOnly && q.offsetValue > 0 && q.limitValue == 0 && normalizeDatabaseDriver(q.driverName) == "mysql" {
		query += " LIMIT 18446744073709551615"
	}
	if !countOnly && q.offsetValue > 0 {
		query += fmt.Sprintf(" OFFSET %d", q.offsetValue)
	}
	return query, append([]any(nil), q.args...), nil
}

// Get executes a SELECT and returns rows as maps.
func (q *QueryBuilder) Get() (result []map[string]any, resultErr error) {
	query, args, err := q.selectSQL(false)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	defer func() { q.recordQuery(started, resultErr) }()
	rows, err := q.executor.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columnNames, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	result = make([]map[string]any, 0)
	for rows.Next() {
		values := make([]any, len(columnNames))
		pointers := make([]any, len(columnNames))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}

		row := make(map[string]any)
		for i, column := range columnNames {
			row[column] = values[i]
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// PageResult contains a page of rows and its total matching row count.
type PageResult struct {
	Rows       []map[string]any
	Page       int
	PerPage    int
	Total      int64
	TotalPages int64
}

// Paginate executes a bounded query and a matching count query.
func (q *QueryBuilder) Paginate(page, perPage int) (*PageResult, error) {
	const maxPerPage = 1000
	if page < 1 || perPage < 1 || perPage > maxPerPage {
		return nil, fmt.Errorf("page must be positive and perPage must be between 1 and %d", maxPerPage)
	}
	maxInt := int(^uint(0) >> 1)
	if page-1 > maxInt/perPage {
		return nil, fmt.Errorf("pagination offset overflows int")
	}
	countSQL, args, err := q.selectSQL(true)
	if err != nil {
		return nil, err
	}
	var total int64
	started := time.Now()
	err = q.executor.QueryRow(countSQL, args...).Scan(&total)
	q.recordQuery(started, err)
	if err != nil {
		return nil, err
	}

	pageQuery := *q
	pageQuery.limitValue = perPage
	pageQuery.offsetValue = (page - 1) * perPage
	rows, err := pageQuery.Get()
	if err != nil {
		return nil, err
	}
	totalPages := int64(0)
	if total > 0 {
		totalPages = (total-1)/int64(perPage) + 1
	}
	return &PageResult{
		Rows:       rows,
		Page:       page,
		PerPage:    perPage,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

// Insert inserts a map of column names and values.
func (q *QueryBuilder) Insert(data map[string]any) (sql.Result, error) {
	query, values, err := q.insertSQL(data)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	result, err := q.executor.Exec(query, values...)
	q.recordQuery(started, err)
	return result, err
}

func (q *QueryBuilder) InsertGetID(data map[string]any, primaryKey string) (int64, error) {
	if !validSQLIdentifier(primaryKey) {
		return 0, fmt.Errorf("invalid primary key %q", primaryKey)
	}
	query, values, err := q.insertSQL(data)
	if err != nil {
		return 0, err
	}
	if isPostgres(q.driverName) {
		query += " RETURNING " + quoteSQLIdentifier(primaryKey, q.driverName)
		var id int64
		started := time.Now()
		err := q.executor.QueryRow(query, values...).Scan(&id)
		q.recordQuery(started, err)
		if err != nil {
			return 0, err
		}
		return id, nil
	}
	started := time.Now()
	result, err := q.executor.Exec(query, values...)
	q.recordQuery(started, err)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (q *QueryBuilder) insertSQL(data map[string]any) (string, []any, error) {
	if q.err != nil {
		return "", nil, q.err
	}
	if len(data) == 0 {
		return "", nil, fmt.Errorf("cannot insert empty data")
	}
	columns := make([]string, 0, len(data))
	for column := range data {
		if !validSQLIdentifier(column) {
			return "", nil, fmt.Errorf("invalid column name %q", column)
		}
		columns = append(columns, column)
	}
	sort.Strings(columns)
	quotedColumns := make([]string, 0, len(columns))
	placeholders := make([]string, 0, len(columns))
	values := make([]any, 0, len(columns))
	for index, column := range columns {
		quotedColumns = append(quotedColumns, quoteSQLIdentifier(column, q.driverName))
		placeholders = append(placeholders, q.placeholder(index+1))
		values = append(values, data[column])
	}
	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quoteSQLIdentifier(q.tableName, q.driverName),
		strings.Join(quotedColumns, ", "),
		strings.Join(placeholders, ", "),
	)
	return query, values, nil
}

// Update updates rows matching a primary key.
func (q *QueryBuilder) Update(id any, primaryKey string, data map[string]any) (int64, error) {
	if q.err != nil {
		return 0, q.err
	}
	if !validSQLIdentifier(primaryKey) {
		return 0, fmt.Errorf("invalid primary key %q", primaryKey)
	}
	if len(data) == 0 {
		return 0, fmt.Errorf("cannot update with empty data")
	}
	assignments := make([]string, 0, len(data))
	values := make([]any, 0, len(data)+1)
	columns := make([]string, 0, len(data))
	for column := range data {
		if !validSQLIdentifier(column) {
			return 0, fmt.Errorf("invalid column name %q", column)
		}
		columns = append(columns, column)
	}
	sort.Strings(columns)
	i := 0
	for _, column := range columns {
		value := data[column]
		i++
		placeholder := q.placeholder(i)
		assignments = append(assignments, quoteSQLIdentifier(column, q.driverName)+" = "+placeholder)
		values = append(values, value)
	}

	i++
	placeholder := q.placeholder(i)
	query := fmt.Sprintf(
		"UPDATE %s SET %s WHERE %s = %s",
		quoteSQLIdentifier(q.tableName, q.driverName),
		strings.Join(assignments, ", "),
		quoteSQLIdentifier(primaryKey, q.driverName),
		placeholder,
	)
	values = append(values, id)
	started := time.Now()
	result, err := q.executor.Exec(query, values...)
	q.recordQuery(started, err)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// UpdateWhere updates rows matching the query's Where conditions.
func (q *QueryBuilder) UpdateWhere(data map[string]any) (int64, error) {
	if q.err != nil {
		return 0, q.err
	}
	if len(q.wheres) == 0 {
		return 0, fmt.Errorf("UpdateWhere requires at least one condition")
	}
	if len(data) == 0 {
		return 0, fmt.Errorf("cannot update with empty data")
	}

	columns := make([]string, 0, len(data))
	for column := range data {
		if !validSQLIdentifier(column) {
			return 0, fmt.Errorf("invalid column name %q", column)
		}
		columns = append(columns, column)
	}
	sort.Strings(columns)

	assignments := make([]string, 0, len(columns))
	values := make([]any, 0, len(columns)+len(q.args))
	for index, column := range columns {
		assignments = append(assignments,
			quoteSQLIdentifier(column, q.driverName)+" = "+q.placeholder(index+1))
		values = append(values, data[column])
	}

	whereSQL := strings.Join(q.wheres, " AND ")
	if isPostgres(q.driverName) {
		whereSQL = offsetPostgresPlaceholders(whereSQL, len(columns))
	}
	values = append(values, q.args...)
	statement := fmt.Sprintf("UPDATE %s SET %s WHERE %s",
		quoteSQLIdentifier(q.tableName, q.driverName),
		strings.Join(assignments, ", "),
		whereSQL,
	)
	started := time.Now()
	result, err := q.executor.Exec(statement, values...)
	q.recordQuery(started, err)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// DeleteWhere deletes rows matching the query's Where conditions.
func (q *QueryBuilder) DeleteWhere() (int64, error) {
	if q.err != nil {
		return 0, q.err
	}
	if len(q.wheres) == 0 {
		return 0, fmt.Errorf("DeleteWhere requires at least one condition")
	}
	statement := fmt.Sprintf("DELETE FROM %s WHERE %s",
		quoteSQLIdentifier(q.tableName, q.driverName),
		strings.Join(q.wheres, " AND "),
	)
	started := time.Now()
	result, err := q.executor.Exec(statement, q.args...)
	q.recordQuery(started, err)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

var postgresPlaceholderPattern = regexp.MustCompile(`\$(\d+)`)

func offsetPostgresPlaceholders(statement string, offset int) string {
	return postgresPlaceholderPattern.ReplaceAllStringFunc(statement, func(placeholder string) string {
		index, err := strconv.Atoi(strings.TrimPrefix(placeholder, "$"))
		if err != nil {
			return placeholder
		}
		return fmt.Sprintf("$%d", index+offset)
	})
}

var sqlIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)

func validSQLIdentifier(identifier string) bool {
	return sqlIdentifierPattern.MatchString(identifier)
}

func validSelectIdentifier(identifier string) bool {
	if identifier == "*" {
		return true
	}
	if strings.HasSuffix(identifier, ".*") {
		return validSQLIdentifier(strings.TrimSuffix(identifier, ".*"))
	}
	return validSQLIdentifier(identifier)
}

func quoteSelectIdentifier(identifier, driverName string) string {
	if identifier == "*" {
		return "*"
	}
	if strings.HasSuffix(identifier, ".*") {
		return quoteSQLIdentifier(strings.TrimSuffix(identifier, ".*"), driverName) + ".*"
	}
	return quoteSQLIdentifier(identifier, driverName)
}

func quoteSQLIdentifier(identifier, driverName string) string {
	if !validSQLIdentifier(identifier) {
		return identifier
	}
	normalized := normalizeDatabaseDriver(driverName)
	if normalized == "" {
		return identifier
	}
	quote := `"`
	if normalized == "mysql" {
		quote = "`"
	}
	parts := strings.Split(identifier, ".")
	for i, part := range parts {
		parts[i] = quote + part + quote
	}
	return strings.Join(parts, ".")
}

func isPostgres(driverName string) bool {
	return normalizeDatabaseDriver(driverName) == "postgres"
}

// Delete removes rows matching a primary key.
func (q *QueryBuilder) Delete(id any, primaryKey string) (int64, error) {
	if q.err != nil {
		return 0, q.err
	}
	if !validSQLIdentifier(primaryKey) {
		return 0, fmt.Errorf("invalid primary key %q", primaryKey)
	}
	started := time.Now()
	result, err := q.executor.Exec(
		fmt.Sprintf("DELETE FROM %s WHERE %s = %s", quoteSQLIdentifier(q.tableName, q.driverName), quoteSQLIdentifier(primaryKey, q.driverName), q.placeholder(1)),
		id,
	)
	q.recordQuery(started, err)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// StructToMap converts struct fields into column/value pairs.
func StructToMap(value any) map[string]any {
	result := make(map[string]any)
	if value == nil {
		return result
	}
	structValue := reflect.ValueOf(value)
	for structValue.Kind() == reflect.Ptr {
		if structValue.IsNil() {
			return result
		}
		structValue = structValue.Elem()
	}
	if structValue.Kind() != reflect.Struct {
		return result
	}
	structType := structValue.Type()
	for i := 0; i < structValue.NumField(); i++ {
		field := structType.Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Type == reflect.TypeOf(BaseEntity{}) ||
			strings.EqualFold(field.Name, "BaseEntity") {
			continue
		}
		column := ""
		if tag := field.Tag.Get("db"); tag != "" {
			column = strings.Split(tag, ",")[0]
			if column == "-" {
				continue
			}
		}
		if column == "" {
			if jsonTag := field.Tag.Get("json"); jsonTag != "" {
				jsonName := strings.Split(jsonTag, ",")[0]
				if jsonName != "-" {
					column = jsonName
				}
			}
		}
		if column == "" {
			continue
		}
		result[column] = structValue.Field(i).Interface()
	}
	return result
}
