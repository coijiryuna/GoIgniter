package system

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestDatabaseIntegrationQueriesTransactionsAndPagination(t *testing.T) {
	driverName := normalizeDatabaseDriver(os.Getenv("GOIGNITER_TEST_DATABASE_DRIVER"))
	dataSourceName := os.Getenv("GOIGNITER_TEST_DATABASE_DSN")
	if driverName == "" || dataSourceName == "" {
		t.Skip("set GOIGNITER_TEST_DATABASE_DRIVER and GOIGNITER_TEST_DATABASE_DSN to run database integration tests")
	}

	db, err := Open(driverName, dataSourceName)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.tablePrefix = ""

	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(random)
	usersTable := "gi_it_" + suffix + "_users"
	postsTable := "gi_it_" + suffix + "_posts"

	autoID := "BIGINT AUTO_INCREMENT"
	if driverName == "postgres" {
		autoID = "BIGSERIAL"
	}
	if _, err := db.sql.Exec(fmt.Sprintf("CREATE TABLE %s (id %s PRIMARY KEY, name VARCHAR(100) NOT NULL)", usersTable, autoID)); err != nil {
		t.Fatal(err)
	}
	defer db.sql.Exec("DROP TABLE " + postsTable)
	defer db.sql.Exec("DROP TABLE " + usersTable)
	if _, err := db.sql.Exec(fmt.Sprintf("CREATE TABLE %s (id %s PRIMARY KEY, user_id BIGINT NOT NULL, title VARCHAR(100) NOT NULL)", postsTable, autoID)); err != nil {
		t.Fatal(err)
	}

	var firstUserID int64
	if err := db.Transaction(context.Background(), func(tx *Tx) error {
		var err error
		firstUserID, err = tx.Table(usersTable).InsertGetID(map[string]any{"name": "Ada"}, "id")
		if err != nil {
			return err
		}
		_, err = tx.Table(postsTable).Insert(map[string]any{"user_id": firstUserID, "title": "Go"})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Table(usersTable).
		Select(usersTable+".name", postsTable+".title").
		LeftJoin(postsTable, usersTable+".id", "=", postsTable+".user_id").
		Where(usersTable+".id", firstUserID).
		Get()
	if err != nil || len(rows) != 1 {
		t.Fatalf("join query failed: rows=%v error=%v", rows, err)
	}

	for _, name := range []string{"Grace", "Linus"} {
		if _, err := db.Table(usersTable).Insert(map[string]any{"name": name}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := db.Table(usersTable).OrderBy("id").Paginate(1, 2)
	if err != nil || page.Total != 3 || len(page.Rows) != 2 {
		t.Fatalf("pagination failed: page=%+v error=%v", page, err)
	}

	rollbackErr := errors.New("exercise rollback")
	if err := db.Transaction(context.Background(), func(tx *Tx) error {
		if _, err := tx.Table(usersTable).Insert(map[string]any{"name": "Rolled back"}); err != nil {
			return err
		}
		return rollbackErr
	}); !errors.Is(err, rollbackErr) {
		t.Fatalf("transaction rollback failed: %v", err)
	}
	rolledBack, err := db.Table(usersTable).Where("name", "Rolled back").Get()
	if err != nil || len(rolledBack) != 0 {
		t.Fatalf("rolled-back row should not exist: rows=%v error=%v", rolledBack, err)
	}
}
