// Generated from tested sources by a one-off script; each template was built
// for wasip1, run, vetted and tested before it was written here.
import Foundation

extension ProjectTemplate {
    static let ginAPI = ProjectTemplate(
        id: "gin-api",
        title: "Gin REST API",
        summary: "A books API with routes, path params, JSON binding and httptest checks.",
        systemImage: "server.rack",
        entryFile: "main.go",
        files: [
            "books.go": """
            package main

            import (
            \t"net/http"
            \t"sort"
            \t"strconv"
            \t"sync"

            \t"github.com/gin-gonic/gin"
            )

            type Book struct {
            \tID     int    `json:"id"`
            \tTitle  string `json:"title"`
            \tAuthor string `json:"author"`
            }

            // library is an in-memory store. Swap it for a database without touching the
            // handlers: they only call its methods.
            type library struct {
            \tmu    sync.Mutex
            \tnext  int
            \tbooks map[int]Book
            }

            func newLibrary() *library { return &library{next: 1, books: map[int]Book{}} }

            func newRouter(lib *library) *gin.Engine {
            \trouter := gin.Default()
            \trouter.GET("/health", func(c *gin.Context) {
            \t\tc.JSON(http.StatusOK, gin.H{"status": "ok"})
            \t})
            \trouter.GET("/books", lib.list)
            \trouter.GET("/books/:id", lib.get)
            \trouter.POST("/books", lib.create)
            \trouter.DELETE("/books/:id", lib.remove)
            \treturn router
            }

            func (lib *library) list(c *gin.Context) {
            \tlib.mu.Lock()
            \tdefer lib.mu.Unlock()
            \tbooks := make([]Book, 0, len(lib.books))
            \tfor _, book := range lib.books {
            \t\tbooks = append(books, book)
            \t}
            \tsort.Slice(books, func(i, j int) bool { return books[i].ID < books[j].ID })
            \tc.JSON(http.StatusOK, books)
            }

            func (lib *library) get(c *gin.Context) {
            \tid, err := strconv.Atoi(c.Param("id"))
            \tif err != nil {
            \t\tc.JSON(http.StatusBadRequest, gin.H{"error": "id must be a number"})
            \t\treturn
            \t}
            \tlib.mu.Lock()
            \tdefer lib.mu.Unlock()
            \tbook, ok := lib.books[id]
            \tif !ok {
            \t\tc.JSON(http.StatusNotFound, gin.H{"error": "no such book"})
            \t\treturn
            \t}
            \tc.JSON(http.StatusOK, book)
            }

            func (lib *library) create(c *gin.Context) {
            \tvar book Book
            \tif err := c.ShouldBindJSON(&book); err != nil || book.Title == "" {
            \t\tc.JSON(http.StatusBadRequest, gin.H{"error": "a book needs a title"})
            \t\treturn
            \t}
            \tlib.mu.Lock()
            \tdefer lib.mu.Unlock()
            \tbook.ID = lib.next
            \tlib.next++
            \tlib.books[book.ID] = book
            \tc.JSON(http.StatusCreated, book)
            }

            func (lib *library) remove(c *gin.Context) {
            \tid, err := strconv.Atoi(c.Param("id"))
            \tif err != nil {
            \t\tc.JSON(http.StatusBadRequest, gin.H{"error": "id must be a number"})
            \t\treturn
            \t}
            \tlib.mu.Lock()
            \tdefer lib.mu.Unlock()
            \tif _, ok := lib.books[id]; !ok {
            \t\tc.JSON(http.StatusNotFound, gin.H{"error": "no such book"})
            \t\treturn
            \t}
            \tdelete(lib.books, id)
            \tc.JSON(http.StatusOK, gin.H{"deleted": id})
            }
            """,
            "books_test.go": """
            package main

            import (
            \t"net/http"
            \t"net/http/httptest"
            \t"strings"
            \t"testing"
            )

            func TestBooks(t *testing.T) {
            \trouter := newRouter(newLibrary())
            \tcases := []struct {
            \t\tname, method, path, body string
            \t\twant                     int
            \t}{
            \t\t{"create", "POST", "/books", `{"title":"Go in Action"}`, http.StatusCreated},
            \t\t{"missing title", "POST", "/books", `{}`, http.StatusBadRequest},
            \t\t{"read", "GET", "/books/1", "", http.StatusOK},
            \t\t{"not a number", "GET", "/books/one", "", http.StatusBadRequest},
            \t\t{"unknown", "GET", "/books/42", "", http.StatusNotFound},
            \t}
            \tfor _, tc := range cases {
            \t\tt.Run(tc.name, func(t *testing.T) {
            \t\t\trecorder := httptest.NewRecorder()
            \t\t\trouter.ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
            \t\t\tif recorder.Code != tc.want {
            \t\t\t\tt.Fatalf("%s %s = %d, want %d: %s", tc.method, tc.path, recorder.Code, tc.want, recorder.Body)
            \t\t\t}
            \t\t})
            \t}
            }
            """,
            "main.go": """
            package main

            import (
            \t"fmt"
            \t"net/http/httptest"
            \t"strings"
            )

            // The sandbox on this device has no sockets, so main plays the requests a
            // client would send straight through the router. On a server, replace the
            // loop with router.Run(":8080") and the same handlers answer real traffic.
            func main() {
            \trouter := newRouter(newLibrary())

            \tcalls := []struct{ method, path, body string }{
            \t\t{"GET", "/health", ""},
            \t\t{"POST", "/books", `{"title":"Learning Go","author":"Jon Bodner"}`},
            \t\t{"POST", "/books", `{"title":""}`},
            \t\t{"GET", "/books", ""},
            \t\t{"GET", "/books/1", ""},
            \t\t{"DELETE", "/books/1", ""},
            \t\t{"GET", "/books/1", ""},
            \t}
            \tfor _, call := range calls {
            \t\trecorder := httptest.NewRecorder()
            \t\trequest := httptest.NewRequest(call.method, call.path, strings.NewReader(call.body))
            \t\trequest.Header.Set("Content-Type", "application/json")
            \t\trouter.ServeHTTP(recorder, request)
            \t\tfmt.Printf("%-6s %-8s %d %s\\n", call.method, call.path, recorder.Code, strings.TrimSpace(recorder.Body.String()))
            \t}
            }
            """,
        ],
        section: .web,
        dependencies: .bundledGin
    )

    static let httpAPI = ProjectTemplate(
        id: "http-api",
        title: "net/http JSON API",
        summary: "Go 1.22 method routing and PathValue: an API with no dependency at all.",
        systemImage: "network",
        entryFile: "main.go",
        files: [
            "main.go": """
            package main

            import (
            \t"fmt"
            \t"net/http/httptest"
            \t"strings"
            )

            // No sockets on this device, so the requests are played through the handler
            // in-process. On a server: http.ListenAndServe(":8080", newServer()).
            func main() {
            \tserver := newServer()
            \tcalls := []struct{ method, path, body string }{
            \t\t{"POST", "/notes", `{"text":"buy coffee"}`},
            \t\t{"POST", "/notes", `{"text":"ship the release"}`},
            \t\t{"GET", "/notes", ""},
            \t\t{"GET", "/notes/2", ""},
            \t\t{"DELETE", "/notes/1", ""},
            \t\t{"GET", "/notes/1", ""},
            \t\t{"PUT", "/notes", ""},
            \t}
            \tfor _, call := range calls {
            \t\trecorder := httptest.NewRecorder()
            \t\tserver.ServeHTTP(recorder, httptest.NewRequest(call.method, call.path, strings.NewReader(call.body)))
            \t\tfmt.Printf("%-6s %-8s %d %s\\n", call.method, call.path, recorder.Code, strings.TrimSpace(recorder.Body.String()))
            \t}
            }
            """,
            "server.go": """
            package main

            import (
            \t"encoding/json"
            \t"net/http"
            \t"sort"
            \t"strconv"
            \t"sync"
            )

            type Note struct {
            \tID   int    `json:"id"`
            \tText string `json:"text"`
            }

            type notes struct {
            \tmu   sync.Mutex
            \tnext int
            \tbyID map[int]Note
            }

            // newServer uses the method and wildcard patterns net/http has understood
            // since Go 1.22: no router dependency at all.
            func newServer() http.Handler {
            \tstore := &notes{next: 1, byID: map[int]Note{}}
            \tmux := http.NewServeMux()
            \tmux.HandleFunc("GET /notes", store.list)
            \tmux.HandleFunc("POST /notes", store.create)
            \tmux.HandleFunc("GET /notes/{id}", store.get)
            \tmux.HandleFunc("DELETE /notes/{id}", store.remove)
            \treturn mux
            }

            func writeJSON(w http.ResponseWriter, status int, value any) {
            \tw.Header().Set("Content-Type", "application/json")
            \tw.WriteHeader(status)
            \t_ = json.NewEncoder(w).Encode(value)
            }

            func (s *notes) list(w http.ResponseWriter, r *http.Request) {
            \ts.mu.Lock()
            \tdefer s.mu.Unlock()
            \tall := make([]Note, 0, len(s.byID))
            \tfor _, note := range s.byID {
            \t\tall = append(all, note)
            \t}
            \tsort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
            \twriteJSON(w, http.StatusOK, all)
            }

            func (s *notes) create(w http.ResponseWriter, r *http.Request) {
            \tvar note Note
            \tif err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&note); err != nil || note.Text == "" {
            \t\twriteJSON(w, http.StatusBadRequest, map[string]string{"error": "a note needs text"})
            \t\treturn
            \t}
            \ts.mu.Lock()
            \tdefer s.mu.Unlock()
            \tnote.ID = s.next
            \ts.next++
            \ts.byID[note.ID] = note
            \twriteJSON(w, http.StatusCreated, note)
            }

            func (s *notes) get(w http.ResponseWriter, r *http.Request) {
            \tid, err := strconv.Atoi(r.PathValue("id"))
            \tif err != nil {
            \t\twriteJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
            \t\treturn
            \t}
            \ts.mu.Lock()
            \tdefer s.mu.Unlock()
            \tnote, ok := s.byID[id]
            \tif !ok {
            \t\twriteJSON(w, http.StatusNotFound, map[string]string{"error": "no such note"})
            \t\treturn
            \t}
            \twriteJSON(w, http.StatusOK, note)
            }

            func (s *notes) remove(w http.ResponseWriter, r *http.Request) {
            \tid, err := strconv.Atoi(r.PathValue("id"))
            \tif err != nil {
            \t\twriteJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a number"})
            \t\treturn
            \t}
            \ts.mu.Lock()
            \tdefer s.mu.Unlock()
            \tdelete(s.byID, id)
            \tw.WriteHeader(http.StatusNoContent)
            }
            """,
            "server_test.go": """
            package main

            import (
            \t"net/http"
            \t"net/http/httptest"
            \t"strings"
            \t"testing"
            )

            func TestNotes(t *testing.T) {
            \tserver := newServer()
            \tsteps := []struct {
            \t\tmethod, path, body string
            \t\twant               int
            \t}{
            \t\t{"POST", "/notes", `{"text":"hello"}`, http.StatusCreated},
            \t\t{"POST", "/notes", `{}`, http.StatusBadRequest},
            \t\t{"GET", "/notes/1", "", http.StatusOK},
            \t\t{"GET", "/notes/9", "", http.StatusNotFound},
            \t\t{"PATCH", "/notes/1", "", http.StatusMethodNotAllowed},
            \t}
            \tfor _, step := range steps {
            \t\trecorder := httptest.NewRecorder()
            \t\tserver.ServeHTTP(recorder, httptest.NewRequest(step.method, step.path, strings.NewReader(step.body)))
            \t\tif recorder.Code != step.want {
            \t\t\tt.Errorf("%s %s = %d, want %d", step.method, step.path, recorder.Code, step.want)
            \t\t}
            \t}
            }
            """,
        ],
        section: .web,
        dependencies: .none
    )
}
