// Generated from tested sources by a one-off script; each template was built
// for wasip1, run, vetted and tested before it was written here.
import Foundation

extension ProjectTemplate {
    static let chiAPI = ProjectTemplate(
        id: "chi-api",
        title: "chi router",
        summary: "Nested routes, URL params and middleware with go-chi/chi.",
        systemImage: "point.3.connected.trianglepath.dotted",
        entryFile: "main.go",
        files: [
            "main.go": """
            package main

            import (
            \t"fmt"
            \t"net/http"
            \t"net/http/httptest"
            \t"strings"

            \t"github.com/go-chi/chi/v5"
            \t"github.com/go-chi/chi/v5/middleware"
            )

            func newRouter() http.Handler {
            \tr := chi.NewRouter()
            \tr.Use(middleware.Recoverer)
            \tr.Use(middleware.SetHeader("Content-Type", "text/plain; charset=utf-8"))

            \tr.Get("/", func(w http.ResponseWriter, r *http.Request) {
            \t\tfmt.Fprintln(w, "welcome")
            \t})
            \tr.Route("/users", func(r chi.Router) {
            \t\tr.Get("/", func(w http.ResponseWriter, r *http.Request) {
            \t\t\tfmt.Fprintln(w, "ada, grace, ken")
            \t\t})
            \t\tr.Get("/{name}", func(w http.ResponseWriter, r *http.Request) {
            \t\t\tfmt.Fprintf(w, "hello, %s\\n", chi.URLParam(r, "name"))
            \t\t})
            \t})
            \treturn r
            }

            // chi is downloaded on the first build (about 60 KB). The sandbox has no
            // sockets, so requests are played in-process; on a server use
            // http.ListenAndServe(":8080", newRouter()).
            func main() {
            \trouter := newRouter()
            \tfor _, path := range []string{"/", "/users", "/users/gopher", "/missing"} {
            \t\trecorder := httptest.NewRecorder()
            \t\trouter.ServeHTTP(recorder, httptest.NewRequest("GET", path, nil))
            \t\tfmt.Printf("GET %-13s %d %s\\n", path, recorder.Code, strings.TrimSpace(recorder.Body.String()))
            \t}
            }
            """,
        ],
        section: .web,
        dependencies: .modules(
            [GoModule.Requirement(path: "github.com/go-chi/chi/v5", version: "v5.5.0", isIndirect: false)],
            sum: """
            github.com/go-chi/chi/v5 v5.5.0 h1:xdKQ1dJmVJsmgahrXSKhUx8NyVPzpwdlyrrQFpMPJgg=
            github.com/go-chi/chi/v5 v5.5.0/go.mod h1:d1IG7GtKPSjPyBP365PH8sAGVHk3qfB/IhjFNRH1wWM=

            """
        )
    )

    static let staticSite = ProjectTemplate(
        id: "static-site",
        title: "Static website",
        summary: "HTML, CSS and JavaScript previewed live, plus html/template in Go.",
        systemImage: "globe",
        entryFile: "web/index.html",
        files: [
            "main.go": """
            package main

            import (
            \t"html/template"
            \t"os"
            )

            // The pages in web/ are served on this device while you edit them: open the
            // preview from the Output pane. This program shows the other half of a Go
            // site, rendering HTML from data with html/template, which escapes whatever
            // it inserts. On a server, serve the folder with
            // http.ListenAndServe(":8080", http.FileServer(http.Dir("web"))).
            type post struct {
            \tTitle, Slug string
            \tMinutes     int
            }

            var page = template.Must(template.New("posts").Parse(`<ul>
            {{range .}}  <li><a href="/posts/{{.Slug}}.html">{{.Title}}</a> · {{.Minutes}} min</li>
            {{end}}</ul>
            `))

            func main() {
            \tposts := []post{
            \t\t{Title: "Hello, site", Slug: "hello", Minutes: 2},
            \t\t{Title: "Why <script> tags are escaped", Slug: "escaping", Minutes: 4},
            \t}
            \tif err := page.Execute(os.Stdout, posts); err != nil {
            \t\tpanic(err)
            \t}
            }
            """,
            "web/about.html": """
            <!doctype html>
            <html lang="en">
            <head>
              <meta charset="utf-8">
              <meta name="viewport" content="width=device-width, initial-scale=1">
              <meta name="description" content="About this site.">
              <title>About</title>
              <link rel="stylesheet" href="/styles.css">
            </head>
            <body>
              <header><a href="/">Home</a> <a href="/about.html">About</a></header>
              <main>
                <h1>About</h1>
                <p>Plain HTML, CSS and a little JavaScript. Go serves it on a server.</p>
              </main>
            </body>
            </html>
            """,
            "web/app.js": """
            const button = document.getElementById("count");
            let clicks = 0;
            button.addEventListener("click", () => {
              clicks += 1;
              button.textContent = `Clicked ${clicks} time${clicks === 1 ? "" : "s"}`;
            });
            """,
            "web/index.html": """
            <!doctype html>
            <html lang="en">
            <head>
              <meta charset="utf-8">
              <meta name="viewport" content="width=device-width, initial-scale=1">
              <meta name="description" content="A small site written and previewed on a phone.">
              <title>My site</title>
              <link rel="stylesheet" href="/styles.css">
            </head>
            <body>
              <header><a href="/">Home</a> <a href="/about.html">About</a></header>
              <main>
                <h1>Hello from GopherForge</h1>
                <p>Edit <code>web/index.html</code> and the preview follows.</p>
                <button id="count">Clicked 0 times</button>
              </main>
              <script src="/app.js"></script>
            </body>
            </html>
            """,
            "web/styles.css": """
            :root { color-scheme: light dark; --accent: #00ADD8; }
            body { font: 17px/1.5 -apple-system, system-ui, sans-serif; margin: 0; }
            header { display: flex; gap: 1rem; padding: 1rem; border-bottom: 1px solid #8884; }
            header a { color: var(--accent); text-decoration: none; font-weight: 600; }
            main { padding: 1.5rem 1rem; max-width: 40rem; margin: 0 auto; }
            button { font: inherit; padding: .6rem 1rem; border-radius: .6rem; border: 0;
              background: var(--accent); color: #fff; }
            """,
        ],
        section: .web,
        dependencies: .none
    )
}
