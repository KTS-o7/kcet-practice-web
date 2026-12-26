package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

//go:embed all:web/dist
var webFS embed.FS

//go:embed corpus
var corpusFS embed.FS

// version is the git commit this binary was built from; scripts/deploy.sh sets it with -ldflags.
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "set-password" {
		os.Exit(setPasswordCmd(os.Args[2:]))
	}
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	dbPath := flag.String("db", "kcet.db", "SQLite database path")
	dev := flag.Bool("dev", false, "dev mode: random session secret, cookies not Secure, serve corpus from disk")
	corpusDir := flag.String("corpus", "corpus", "corpus directory to read in dev mode, or to validate with -check-corpus")
	validate := flag.Bool("check-corpus", false, "validate the corpus and exit: no database, no server")
	flag.Parse()

	embedded, _ := fs.Sub(corpusFS, "corpus")

	// -check-corpus is for contributors: it loads the corpus and stops. No database, no server,
	// no account. Without -corpus it checks the corpus embedded in the binary.
	if *validate {
		cfs := embedded
		if corpusFlagSet() {
			cfs = os.DirFS(*corpusDir)
		}
		os.Exit(checkCorpus(cfs))
	}

	cfs := embedded
	if *dev {
		cfs = os.DirFS(*corpusDir) // pick up corpus edits without rebuilding
	}
	exams, err := LoadExams(cfs)
	if err != nil {
		log.Fatalf("corpus: %v", err)
	}
	for _, e := range exams.List {
		log.Printf("exam %s: %d questions (%d flagged), %d papers", e.Profile.ID, len(e.Questions), e.Flagged, len(e.Papers))
	}

	store, err := OpenStore(*dbPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}

	secret := []byte(os.Getenv("KCET_SECRET"))
	if len(secret) < 32 {
		if !*dev {
			log.Fatal("KCET_SECRET must be at least 32 bytes")
		}
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
	}

	app := &App{exams: exams, store: store, auth: &Auth{secret: secret, secure: !*dev, failures: map[string][]time.Time{}}, admins: parseAdmins(os.Getenv("KCET_ADMINS"))}
	log.Printf("version %s, admins: %d", version, len(app.admins))
	mux := http.NewServeMux()
	app.routes(mux)

	// Images are served per exam, from that exam's images folder. A folder that does not exist
	// has no files, so an exam without images simply 404s.
	mux.Handle("GET /img/{exam}/{name}", app.authedHandler(func(w http.ResponseWriter, r *http.Request) {
		exam := app.exams.ByID[r.PathValue("exam")]
		if exam == nil {
			http.NotFound(w, r)
			return
		}
		imgs, _ := fs.Sub(cfs, path.Join(exam.Profile.ID, "images"))
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		http.StripPrefix("/img/"+exam.Profile.ID+"/", http.FileServer(http.FS(imgs))).ServeHTTP(w, r)
	}))

	dist, _ := fs.Sub(webFS, "web/dist")
	mux.Handle("GET /", spa(dist, app.examSummaries()))

	srv := &http.Server{Addr: *addr, Handler: securityHeaders(mux), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("listening on http://%s", *addr)
	log.Fatal(srv.ListenAndServe())
}

// corpusFlagSet reports whether -corpus was given on the command line. The flag has a default
// (the corpus folder beside the binary), and -check-corpus must tell "the embedded corpus" from
// "that folder on disk".
func corpusFlagSet() bool {
	set := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "corpus" {
			set = true
		}
	})
	return set
}

// checkCorpus loads a corpus and reports what it found, one line per exam. It returns the exit
// code: 0 when every exam loads, 1 when one does not, with the loader's error on stderr.
func checkCorpus(cfs fs.FS) int {
	exams, err := LoadExams(cfs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "corpus: %v\n", err)
		return 1
	}
	for _, e := range exams.List {
		fmt.Printf("%s: %d sections, %d questions (%d flagged), %d papers\n",
			e.Profile.ID, len(e.Profile.Sections), len(e.Questions), e.Flagged, len(e.Papers))
	}
	return 0
}

func (app *App) authedHandler(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := app.session(w, r); !ok {
			http.Error(w, "not logged in", http.StatusUnauthorized)
			return
		}
		h(w, r)
	}
}

var reviewPath = regexp.MustCompile("^/results/([0-9a-f]{18})$")

// Fetch only what the signed-in page will immediately request. Anonymous
// CORS matches fetch with same-origin credentials, allowing preload reuse.
// The cookie is a hint only. Every endpoint still checks the session.
func preloadPage(h http.Header, r *http.Request, exams []map[string]string) {
	preload := func(endpoint string) {
		h.Add("Link", "<"+endpoint+">; rel=preload; as=fetch; crossorigin=anonymous")
	}
	if r.URL.Path == "/" && len(exams) == 1 && !r.URL.Query().Has("exam") {
		base := "/api/exams/" + exams[0]["id"]
		preload("/api/me")
		preload(base + "/meta")
		preload(base + "/stats")
		preload(base + "/attempts")
	} else if match := reviewPath.FindStringSubmatch(r.URL.Path); match != nil {
		preload("/api/me")
		preload("/api/attempts/" + match[1])
		// With multiple exams only the attempt knows the correct profile.
		if len(exams) == 1 {
			preload("/api/exams/" + exams[0]["id"] + "/meta")
		}
	}
}

// spa serves built assets; unknown paths get index.html so client routing works.
func spa(dist fs.FS, exams []map[string]string) http.Handler {
	files := http.FileServer(http.FS(dist))
	index, _ := fs.ReadFile(dist, "index.html")
	// Only public data is embedded. A cookie saves a round trip for guests,
	// but every protected endpoint still verifies the session itself.
	shell := func(hasCookie bool) []byte {
		data, _ := json.Marshal(map[string]any{"exams": exams, "hasCookie": hasCookie})
		return bytes.Replace(index, []byte(`id="kaagada-catalog">null`), append([]byte(`id="kaagada-catalog">`), data...), 1)
	}
	guest, returning := shell(false), shell(true)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "robots.txt" {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
			return
		}
		if p != "" && p != "index.html" {
			if st, err := fs.Stat(dist, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(p, "api/") || path.Ext(p) != "" {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Add("Vary", "Cookie")
		if _, err := r.Cookie(cookieName); err == nil {
			preloadPage(w.Header(), r, exams)
			_, _ = w.Write(returning)
		} else {
			_, _ = w.Write(guest)
		}
	})
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Robots-Tag", "noindex, nofollow")
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "same-origin")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Content-Security-Policy", "default-src 'self'; frame-src https://online.2iim.com; img-src 'self' data:; style-src 'self' 'unsafe-inline'; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		h.ServeHTTP(w, r)
	})
}
