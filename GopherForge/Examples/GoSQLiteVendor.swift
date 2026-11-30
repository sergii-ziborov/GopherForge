import Foundation

/// `gopherforge.app/sqlite`, the database/sql driver for SQLite on this device.
///
/// Vendored into a project like the Gin subset, so it builds offline. The Go
/// half encodes each call as JSON for `SQLiteGuestBridge`, which runs it in
/// the system SQLite. The driver name and DSN parameters follow
/// modernc.org/sqlite, so on a server only the import changes.
enum GoSQLiteVendor {
    static let modulePath = "gopherforge.app/sqlite"
    static let version = "v0.0.0-gopherforge"

    /// The vendor tree, keyed by project path.
    static var vendorFiles: [String: String] {
        var files: [String: String] = [
            "vendor/\(modulePath)/README.md": """
            # gopherforge.app/sqlite

            SQLite for Go programs inside GopherForge. Statements run in the
            system SQLite of the iPhone or iPad. Open databases under /sandbox;
            they are kept with the project and listed in Project > Databases.
            On any other system, import _ "modernc.org/sqlite" instead.
            """,
        ]
        for (name, source) in sources {
            files["vendor/\(modulePath)/\(name)"] = source
        }
        return files
    }

    /// The project's files with this driver vendored and required, the way
    /// the package installer adds a module. Nil when the project already has
    /// it, or has no go.mod to require it from.
    static func adding(to files: [String: String]) -> [String: String]? {
        let prefix = "vendor/\(modulePath)/"
        guard files["go.mod"] != nil, !files.keys.contains(where: { $0.hasPrefix(prefix) }) else { return nil }
        var vendored: [String: String] = [:]
        for (path, source) in vendorFiles where path.hasPrefix(prefix) {
            vendored[String(path.dropFirst(prefix.count))] = source
        }
        var result = GoVendorWriter.apply(
            installation: GoVendorWriter.Installation(
                reference: GoModuleReference(path: modulePath, version: version),
                packages: [modulePath]
            ),
            vendoredFiles: vendored,
            goSumLines: "",
            to: files
        )
        // A local driver has no checksum; leave go.sum as it was.
        result["go.sum"] = files["go.sum"]
        return result
    }

    /// The `modules.txt` stanza for this module.
    static let modulesStanza = """
    # \(modulePath) \(version)
    ## explicit; go 1.24
    \(modulePath)

    """

    static let sources: [String: String] = [
        "host_other.go": """
        //go:build !wasip1

        package sqlite

        import "errors"

        // Outside GopherForge there is no host to call. Use modernc.org/sqlite,
        // which registers the same driver name: change the import and nothing else.
        func hostCall([]byte) ([]byte, error) {
        \treturn nil, errors.New(`sqlite: gopherforge.app/sqlite runs inside GopherForge only; on other systems import _ "modernc.org/sqlite"`)
        }
        """,
        "host_wasip1.go": """
        //go:build wasip1

        package sqlite

        import (
        \t"errors"
        \t"unsafe"
        )

        //go:wasmimport gopherforge_sqlite call
        func gopherforgeCall(request unsafe.Pointer, length uint32) int32

        //go:wasmimport gopherforge_sqlite read
        func gopherforgeRead(buffer unsafe.Pointer, capacity uint32) int32

        func hostCall(body []byte) ([]byte, error) {
        \tif len(body) == 0 {
        \t\treturn nil, errors.New("sqlite: empty request")
        \t}
        \tsize := gopherforgeCall(unsafe.Pointer(&body[0]), uint32(len(body)))
        \tif size < 0 {
        \t\treturn nil, errors.New("sqlite: the host refused the request")
        \t}
        \tif size == 0 {
        \t\treturn nil, errors.New("sqlite: empty reply from the host")
        \t}
        \treply := make([]byte, size)
        \tread := gopherforgeRead(unsafe.Pointer(&reply[0]), uint32(size))
        \treturn reply[:read], nil
        }
        """,
        "sqlite.go": """
        // Package sqlite is a database/sql driver for SQLite inside GopherForge on
        // iPhone and iPad.
        //
        // Import it for its side effect and open databases under /sandbox:
        //
        //\timport _ "gopherforge.app/sqlite"
        //
        //\tdb, err := sql.Open("sqlite", "/sandbox/app.db?_pragma=foreign_keys(1)")
        //
        // The driver name and the DSN parameters follow modernc.org/sqlite, so on a
        // server the import line is the only change. Statements run in the system
        // SQLite of the device through the app; files written under /sandbox are kept
        // with the project and can be browsed in Project > Databases.
        package sqlite

        import (
        \t"context"
        \t"database/sql"
        \t"database/sql/driver"
        \t"encoding/base64"
        \t"encoding/json"
        \t"errors"
        \t"fmt"
        \t"io"
        \t"math"
        \t"strconv"
        \t"strings"
        \t"time"
        )

        func init() {
        \tsql.Register("sqlite", &Driver{})
        }

        // Driver opens connections through the GopherForge host.
        type Driver struct{}

        // Error is an error reported by SQLite.
        type Error struct{ Message string }

        func (e *Error) Error() string { return "sqlite: " + e.Message }

        type wireValue struct {
        \tN string          `json:"n,omitempty"`
        \tT string          `json:"t"`
        \tV json.RawMessage `json:"v,omitempty"`
        }

        type request struct {
        \tOp   string      `json:"op"`
        \tConn int         `json:"conn,omitempty"`
        \tName string      `json:"name,omitempty"`
        \tSQL  string      `json:"sql,omitempty"`
        \tArgs []wireValue `json:"args,omitempty"`
        }

        type response struct {
        \tError   string        `json:"error"`
        \tConn    int           `json:"conn"`
        \tColumns []string      `json:"columns"`
        \tTypes   []string      `json:"types"`
        \tRows    [][]wireValue `json:"rows"`
        \tChanges int64         `json:"changes"`
        \tLastID  string        `json:"lastID"`
        }

        func roundTrip(req request) (*response, error) {
        \tbody, err := json.Marshal(req)
        \tif err != nil {
        \t\treturn nil, err
        \t}
        \traw, err := hostCall(body)
        \tif err != nil {
        \t\treturn nil, err
        \t}
        \tvar resp response
        \tif err := json.Unmarshal(raw, &resp); err != nil {
        \t\treturn nil, fmt.Errorf("sqlite: unreadable reply from the host: %w", err)
        \t}
        \tif resp.Error != "" {
        \t\treturn nil, &Error{Message: resp.Error}
        \t}
        \treturn &resp, nil
        }

        // Open connects to the database named by dsn.
        func (d *Driver) Open(dsn string) (driver.Conn, error) {
        \tresp, err := roundTrip(request{Op: "open", Name: dsn})
        \tif err != nil {
        \t\treturn nil, err
        \t}
        \treturn &conn{id: resp.Conn}, nil
        }

        type conn struct {
        \tid     int
        \tclosed bool
        }

        func (c *conn) Prepare(query string) (driver.Stmt, error) {
        \treturn &stmt{conn: c, query: query}, nil
        }

        func (c *conn) PrepareContext(_ context.Context, query string) (driver.Stmt, error) {
        \treturn c.Prepare(query)
        }

        func (c *conn) Close() error {
        \tif c.closed {
        \t\treturn nil
        \t}
        \tc.closed = true
        \t_, err := roundTrip(request{Op: "close", Conn: c.id})
        \treturn err
        }

        func (c *conn) Begin() (driver.Tx, error) {
        \treturn c.BeginTx(context.Background(), driver.TxOptions{})
        }

        func (c *conn) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
        \tif opts.Isolation != driver.IsolationLevel(sql.LevelDefault) && opts.Isolation != driver.IsolationLevel(sql.LevelSerializable) {
        \t\treturn nil, errors.New("sqlite: only the default and serializable isolation levels exist")
        \t}
        \tif _, err := c.exec("BEGIN", nil); err != nil {
        \t\treturn nil, err
        \t}
        \treturn &tx{conn: c}, nil
        }

        func (c *conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
        \treturn c.exec(query, args)
        }

        func (c *conn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
        \treturn c.query(query, args)
        }

        func (c *conn) CheckNamedValue(nv *driver.NamedValue) error {
        \tswitch value := nv.Value.(type) {
        \tcase nil, int64, float64, bool, []byte, string, time.Time:
        \t\treturn nil
        \tcase int:
        \t\tnv.Value = int64(value)
        \tcase int32:
        \t\tnv.Value = int64(value)
        \tcase uint32:
        \t\tnv.Value = int64(value)
        \tcase uint64:
        \t\tif value > math.MaxInt64 {
        \t\t\treturn fmt.Errorf("sqlite: %d does not fit in a 64-bit signed integer", value)
        \t\t}
        \t\tnv.Value = int64(value)
        \tcase float32:
        \t\tnv.Value = float64(value)
        \tdefault:
        \t\tconverted, err := driver.DefaultParameterConverter.ConvertValue(nv.Value)
        \t\tif err != nil {
        \t\t\treturn err
        \t\t}
        \t\tnv.Value = converted
        \t}
        \treturn nil
        }

        func encodeArgs(args []driver.NamedValue) ([]wireValue, error) {
        \tout := make([]wireValue, 0, len(args))
        \tfor _, arg := range args {
        \t\tvar w wireValue
        \t\tw.N = arg.Name
        \t\tswitch value := arg.Value.(type) {
        \t\tcase nil:
        \t\t\tw.T = "n"
        \t\tcase int64:
        \t\t\tw.T, w.V = "i", quote(strconv.FormatInt(value, 10))
        \t\tcase bool:
        \t\t\tw.T = "i"
        \t\t\tif value {
        \t\t\t\tw.V = quote("1")
        \t\t\t} else {
        \t\t\t\tw.V = quote("0")
        \t\t\t}
        \t\tcase float64:
        \t\t\tif math.IsNaN(value) || math.IsInf(value, 0) {
        \t\t\t\tw.T = "n"
        \t\t\t\tbreak
        \t\t\t}
        \t\t\traw, _ := json.Marshal(value)
        \t\t\tw.T, w.V = "f", raw
        \t\tcase string:
        \t\t\tw.T, w.V = "s", quote(value)
        \t\tcase []byte:
        \t\t\tw.T, w.V = "b", quote(base64.StdEncoding.EncodeToString(value))
        \t\tcase time.Time:
        \t\t\tw.T, w.V = "s", quote(value.Format("2006-01-02 15:04:05.999999999-07:00"))
        \t\tdefault:
        \t\t\treturn nil, fmt.Errorf("sqlite: cannot store a %T", arg.Value)
        \t\t}
        \t\tout = append(out, w)
        \t}
        \treturn out, nil
        }

        func quote(s string) json.RawMessage {
        \traw, _ := json.Marshal(s)
        \treturn raw
        }

        func (c *conn) exec(query string, args []driver.NamedValue) (driver.Result, error) {
        \twire, err := encodeArgs(args)
        \tif err != nil {
        \t\treturn nil, err
        \t}
        \tresp, err := roundTrip(request{Op: "exec", Conn: c.id, SQL: query, Args: wire})
        \tif err != nil {
        \t\treturn nil, err
        \t}
        \tlast, _ := strconv.ParseInt(resp.LastID, 10, 64)
        \treturn result{lastID: last, changes: resp.Changes}, nil
        }

        func (c *conn) query(query string, args []driver.NamedValue) (driver.Rows, error) {
        \twire, err := encodeArgs(args)
        \tif err != nil {
        \t\treturn nil, err
        \t}
        \tresp, err := roundTrip(request{Op: "query", Conn: c.id, SQL: query, Args: wire})
        \tif err != nil {
        \t\treturn nil, err
        \t}
        \treturn &rows{columns: resp.Columns, types: resp.Types, data: resp.Rows}, nil
        }

        type result struct{ lastID, changes int64 }

        func (r result) LastInsertId() (int64, error) { return r.lastID, nil }
        func (r result) RowsAffected() (int64, error) { return r.changes, nil }

        type tx struct{ conn *conn }

        func (t *tx) Commit() error {
        \t_, err := t.conn.exec("COMMIT", nil)
        \treturn err
        }

        func (t *tx) Rollback() error {
        \t_, err := t.conn.exec("ROLLBACK", nil)
        \treturn err
        }

        type stmt struct {
        \tconn  *conn
        \tquery string
        }

        func (s *stmt) Close() error  { return nil }
        func (s *stmt) NumInput() int { return -1 }

        func (s *stmt) Exec(args []driver.Value) (driver.Result, error) {
        \treturn s.conn.exec(s.query, named(args))
        }

        func (s *stmt) Query(args []driver.Value) (driver.Rows, error) {
        \treturn s.conn.query(s.query, named(args))
        }

        func (s *stmt) ExecContext(_ context.Context, args []driver.NamedValue) (driver.Result, error) {
        \treturn s.conn.exec(s.query, args)
        }

        func (s *stmt) QueryContext(_ context.Context, args []driver.NamedValue) (driver.Rows, error) {
        \treturn s.conn.query(s.query, args)
        }

        func named(args []driver.Value) []driver.NamedValue {
        \tout := make([]driver.NamedValue, len(args))
        \tfor i, value := range args {
        \t\tout[i] = driver.NamedValue{Ordinal: i + 1, Value: value}
        \t}
        \treturn out
        }

        type rows struct {
        \tcolumns []string
        \ttypes   []string
        \tdata    [][]wireValue
        \tnext    int
        }

        func (r *rows) Columns() []string { return r.columns }
        func (r *rows) Close() error      { r.data = nil; return nil }

        func (r *rows) ColumnTypeDatabaseTypeName(index int) string {
        \tif index < len(r.types) {
        \t\treturn strings.ToUpper(r.types[index])
        \t}
        \treturn ""
        }

        func (r *rows) Next(dest []driver.Value) error {
        \tif r.next >= len(r.data) {
        \t\treturn io.EOF
        \t}
        \trow := r.data[r.next]
        \tr.next++
        \tfor i := range dest {
        \t\tif i >= len(row) {
        \t\t\tdest[i] = nil
        \t\t\tcontinue
        \t\t}
        \t\tvalue, err := decode(row[i], r.ColumnTypeDatabaseTypeName(i))
        \t\tif err != nil {
        \t\t\treturn err
        \t\t}
        \t\tdest[i] = value
        \t}
        \treturn nil
        }

        var timeLayouts = []string{
        \t"2006-01-02 15:04:05.999999999-07:00",
        \ttime.RFC3339Nano,
        \t"2006-01-02 15:04:05.999999999",
        \t"2006-01-02T15:04:05.999999999",
        \t"2006-01-02 15:04",
        \t"2006-01-02",
        }

        func decode(w wireValue, declared string) (driver.Value, error) {
        \tswitch w.T {
        \tcase "n":
        \t\treturn nil, nil
        \tcase "i":
        \t\tvar text string
        \t\tif err := json.Unmarshal(w.V, &text); err != nil {
        \t\t\treturn nil, err
        \t\t}
        \t\treturn strconv.ParseInt(text, 10, 64)
        \tcase "f":
        \t\tvar number float64
        \t\terr := json.Unmarshal(w.V, &number)
        \t\treturn number, err
        \tcase "s":
        \t\tvar text string
        \t\tif err := json.Unmarshal(w.V, &text); err != nil {
        \t\t\treturn nil, err
        \t\t}
        \t\t// Like modernc.org/sqlite: a DATE, DATETIME or TIMESTAMP column
        \t\t// scans into time.Time when its text is a time.
        \t\tif declared == "DATE" || declared == "DATETIME" || declared == "TIMESTAMP" {
        \t\t\tfor _, layout := range timeLayouts {
        \t\t\t\tif parsed, err := time.Parse(layout, text); err == nil {
        \t\t\t\t\treturn parsed, nil
        \t\t\t\t}
        \t\t\t}
        \t\t}
        \t\treturn text, nil
        \tcase "b":
        \t\tvar text string
        \t\tif err := json.Unmarshal(w.V, &text); err != nil {
        \t\t\treturn nil, err
        \t\t}
        \t\treturn base64.StdEncoding.DecodeString(text)
        \t}
        \treturn nil, fmt.Errorf("sqlite: unknown value type %q", w.T)
        }

        var (
        \t_ driver.ConnBeginTx                    = (*conn)(nil)
        \t_ driver.ExecerContext                  = (*conn)(nil)
        \t_ driver.QueryerContext                 = (*conn)(nil)
        \t_ driver.NamedValueChecker              = (*conn)(nil)
        \t_ driver.ConnPrepareContext             = (*conn)(nil)
        \t_ driver.StmtExecContext                = (*stmt)(nil)
        \t_ driver.StmtQueryContext               = (*stmt)(nil)
        \t_ driver.RowsColumnTypeDatabaseTypeName = (*rows)(nil)
        )
        """,
    ]
}
