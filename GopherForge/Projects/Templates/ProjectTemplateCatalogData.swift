// Generated from tested sources by a one-off script; each template was built
// for wasip1, run, vetted and tested before it was written here.
import Foundation

extension ProjectTemplate {
    static let sqliteApp = ProjectTemplate(
        id: "sqlite-app",
        title: "SQLite app",
        summary: "database/sql with migrations, STRICT tables, UPSERT and tests; data kept between runs.",
        systemImage: "cylinder.split.1x2",
        entryFile: "main.go",
        files: [
            "main.go": """
            package main

            import (
            \t"database/sql"
            \t"fmt"
            \t"log"

            \t// GopherForge's driver: SQLite on this device, registered as "sqlite".
            \t// On a server, import _ "modernc.org/sqlite" instead and point dsn at a
            \t// real path; the driver name and the _pragma parameters stay the same.
            \t_ "gopherforge.app/sqlite"
            )

            // Files under /sandbox are kept with the project between runs. Open
            // Project > Databases to browse tasks.db, or to run your own SQL against it.
            const dsn = "/sandbox/tasks.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(3000)"

            func main() {
            \tdb, err := sql.Open("sqlite", dsn)
            \tif err != nil {
            \t\tlog.Fatal(err)
            \t}
            \tdefer db.Close()
            \tdb.SetMaxOpenConns(1) // one writer: SQLite's own rule, made explicit

            \tstore, err := Open(db)
            \tif err != nil {
            \t\tlog.Fatal(err)
            \t}

            \truns, err := store.RecordRun()
            \tif err != nil {
            \t\tlog.Fatal(err)
            \t}
            \tfmt.Printf("This program has run %d time(s); the count lives in tasks.db.\\n", runs)

            \tif runs == 1 {
            \t\tfor _, title := range []string{"Read about STRICT tables", "Try an UPSERT", "Open Project > Databases"} {
            \t\t\tif _, err := store.Add(title); err != nil {
            \t\t\t\tlog.Fatal(err)
            \t\t\t}
            \t\t}
            \t}
            \tif err := store.Complete(runs%3 + 1); err != nil {
            \t\tlog.Fatal(err)
            \t}

            \ttasks, err := store.List()
            \tif err != nil {
            \t\tlog.Fatal(err)
            \t}
            \tfor _, task := range tasks {
            \t\tmark := " "
            \t\tif task.Done {
            \t\t\tmark = "x"
            \t\t}
            \t\tfmt.Printf("[%s] %d. %s\\n", mark, task.ID, task.Title)
            \t}
            }
            """,
            "store.go": """
            package main

            import (
            \t"database/sql"
            \t"fmt"
            )

            type Task struct {
            \tID    int64
            \tTitle string
            \tDone  bool
            }

            type Store struct{ db *sql.DB }

            // migrations run in order; PRAGMA user_version remembers how many have run.
            var migrations = []string{
            \t`CREATE TABLE tasks (
            \t\tid    INTEGER PRIMARY KEY,
            \t\ttitle TEXT    NOT NULL UNIQUE,
            \t\tdone  INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1))
            \t) STRICT`,
            \t`CREATE TABLE runs (
            \t\tid INTEGER PRIMARY KEY,
            \t\tat TEXT NOT NULL DEFAULT (datetime('now'))
            \t) STRICT`,
            }

            func Open(db *sql.DB) (*Store, error) {
            \tvar version int
            \tif err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
            \t\treturn nil, err
            \t}
            \tfor version < len(migrations) {
            \t\ttx, err := db.Begin()
            \t\tif err != nil {
            \t\t\treturn nil, err
            \t\t}
            \t\tif _, err := tx.Exec(migrations[version]); err != nil {
            \t\t\ttx.Rollback()
            \t\t\treturn nil, fmt.Errorf("migration %d: %w", version+1, err)
            \t\t}
            \t\tversion++
            \t\t// PRAGMA takes no parameters, so the number is formatted in.
            \t\tif _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version)); err != nil {
            \t\t\ttx.Rollback()
            \t\t\treturn nil, err
            \t\t}
            \t\tif err := tx.Commit(); err != nil {
            \t\t\treturn nil, err
            \t\t}
            \t}
            \treturn &Store{db: db}, nil
            }

            func (s *Store) RecordRun() (int, error) {
            \tif _, err := s.db.Exec(`INSERT INTO runs DEFAULT VALUES`); err != nil {
            \t\treturn 0, err
            \t}
            \tvar count int
            \terr := s.db.QueryRow(`SELECT count(*) FROM runs`).Scan(&count)
            \treturn count, err
            }

            // Add inserts a task, or returns the existing one with the same title:
            // an UPSERT with RETURNING, both SQLite 3.35+.
            func (s *Store) Add(title string) (int64, error) {
            \tvar id int64
            \terr := s.db.QueryRow(`
            \t\tINSERT INTO tasks (title) VALUES (?)
            \t\tON CONFLICT (title) DO UPDATE SET title = excluded.title
            \t\tRETURNING id`, title).Scan(&id)
            \treturn id, err
            }

            func (s *Store) Complete(id int) error {
            \t_, err := s.db.Exec(`UPDATE tasks SET done = 1 WHERE id = ?`, id)
            \treturn err
            }

            func (s *Store) List() ([]Task, error) {
            \trows, err := s.db.Query(`SELECT id, title, done FROM tasks ORDER BY id`)
            \tif err != nil {
            \t\treturn nil, err
            \t}
            \tdefer rows.Close()
            \tvar tasks []Task
            \tfor rows.Next() {
            \t\tvar task Task
            \t\tif err := rows.Scan(&task.ID, &task.Title, &task.Done); err != nil {
            \t\t\treturn nil, err
            \t\t}
            \t\ttasks = append(tasks, task)
            \t}
            \treturn tasks, rows.Err()
            }
            """,
            "store_test.go": """
            package main

            import (
            \t"database/sql"
            \t"testing"

            \t_ "gopherforge.app/sqlite"
            )

            // Each test gets its own in-memory database: nothing on disk, nothing shared.
            func newStore(t *testing.T) *Store {
            \tt.Helper()
            \tdb, err := sql.Open("sqlite", ":memory:")
            \tif err != nil {
            \t\tt.Fatal(err)
            \t}
            \tdb.SetMaxOpenConns(1) // :memory: is per connection
            \tt.Cleanup(func() { db.Close() })
            \tstore, err := Open(db)
            \tif err != nil {
            \t\tt.Fatal(err)
            \t}
            \treturn store
            }

            func TestAddIsIdempotent(t *testing.T) {
            \tstore := newStore(t)
            \tfirst, err := store.Add("write tests")
            \tif err != nil {
            \t\tt.Fatal(err)
            \t}
            \tagain, err := store.Add("write tests")
            \tif err != nil {
            \t\tt.Fatal(err)
            \t}
            \tif first != again {
            \t\tt.Fatalf("same title got ids %d and %d", first, again)
            \t}
            }

            func TestStrictTableRejectsWrongTypes(t *testing.T) {
            \tstore := newStore(t)
            \tif _, err := store.db.Exec(`INSERT INTO tasks (title, done) VALUES ('x', 'yes')`); err == nil {
            \t\tt.Fatal("a STRICT table accepted text in an INTEGER column")
            \t}
            }

            func TestCompleteAndList(t *testing.T) {
            \tstore := newStore(t)
            \tid, _ := store.Add("ship")
            \tif err := store.Complete(int(id)); err != nil {
            \t\tt.Fatal(err)
            \t}
            \ttasks, err := store.List()
            \tif err != nil || len(tasks) != 1 || !tasks[0].Done {
            \t\tt.Fatalf("tasks = %+v, err = %v", tasks, err)
            \t}
            }
            """,
        ],
        section: .data,
        dependencies: .bundledSQLite
    )
}
