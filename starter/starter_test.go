package starter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"

	"openholm.com/core/app"
	"openholm.com/core/auth"
	"openholm.com/core/config"
	"openholm.com/core/module"
	"openholm.com/core/preview"
	"openholm.com/core/site"
	"openholm.com/core/themetest"
	"openholm.com/modules/blocks"
	"openholm.com/modules/blog"
	"openholm.com/modules/content"
	"openholm.com/modules/organization"
	"openholm.com/modules/pages"
	"openholm.com/modules/seo"
	"openholm.com/modules/taxonomy"
)

// dbCapture hands the app's database to the test.
type dbCapture struct{ db **bun.DB }

func (dbCapture) Info() module.Info { return module.Info{Name: "dbcapture", Version: "0.1.0"} }
func (d dbCapture) Register(r module.Registrar) error {
	*d.db = r.DB()
	return nil
}

type env struct {
	app  *app.App
	b    *blocks.Module
	c    *content.Module
	tax  *taxonomy.Module // nil without the blog
	db   *bun.DB
	site site.Site
	api  caller // the admin API, signed in
}

// caller sends a request to the admin API (paths under /api/v1).
type caller func(method, path string, body any) *httptest.ResponseRecorder

// newEnv builds the real stack (blocks, content, pages, seo, taxonomy, blog and the starter theme), migrated, with
// one site on starter (en, the default, and uk).
func newEnv(t *testing.T) env { return newEnvWith(t, true) }

// newEnvWith builds the stack with or without taxonomy and blog: starter works either way.
func newEnvWith(t *testing.T, withBlog bool) env { return build(t, withBlog, false) }

// newEnvOrg builds the stack without the blog and with the organization module.
func newEnvOrg(t *testing.T) env { return build(t, false, true) }

func build(t *testing.T, withBlog, withOrg bool) env {
	t.Helper()
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	e := env{}
	e.b = blocks.New()
	e.c = content.New(e.b)
	cfg := config.Config{Addr: "127.0.0.1:0", DataDir: t.TempDir(), AdminHost: "admin.localhost"}
	parts := []module.Module{e.b, e.c, pages.New(e.c), seo.New(e.c), dbCapture{&e.db}, New()}
	if withBlog {
		e.tax = taxonomy.New(e.c)
		parts = append(parts, e.tax, blog.New(e.c, e.tax))
	}
	if withOrg {
		parts = append(parts, organization.New(e.c))
	}
	a, err := app.New(context.Background(), cfg, parts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	if err := a.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.app = a
	e.site, err = a.Sites().Create(context.Background(), site.CreateInput{Name: "Starter site", Host: "s.localhost", DefaultLocale: "en", Theme: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	if withBlog {
		if err := a.AddLocale(context.Background(), e.site.ID, "uk"); err != nil {
			t.Fatal(err)
		}
		e.api = e.adminAs(t)
	}
	return e
}

// adminAs signs in a new user with the site role admin and returns a caller of the admin API.
func (e env) adminAs(t *testing.T) caller {
	t.Helper()
	ctx := context.Background()
	users := auth.NewStore(e.db)
	roles, err := users.ListRoles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var role *int64
	for _, r := range roles {
		if r.Key == "admin" {
			role = &r.ID
		}
	}
	if role == nil {
		t.Fatal("no role admin")
	}
	u, err := users.CreateUser(ctx, "admin@example.test", "Ed Admin", "correct horse battery staple", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.SetSiteRole(ctx, u.ID, e.site.ID, role); err != nil {
		t.Fatal(err)
	}
	session, err := users.NewSession(ctx, u.ID, "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	return func(method, path string, body any) *httptest.ResponseRecorder {
		var rd io.Reader = http.NoBody
		if body != nil {
			raw, _ := json.Marshal(body)
			rd = strings.NewReader(string(raw))
		}
		req := httptest.NewRequest(method, "/api/v1"+path, rd)
		req.Host = "admin.localhost"
		req.Header.Set("X-Openholm", "1")
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "openholm_session", Value: session})
		rec := httptest.NewRecorder()
		e.app.Handler().ServeHTTP(rec, req)
		return rec
	}
}

func (e env) put(t *testing.T, slug string, bs ...blocks.Block) {
	t.Helper()
	_, err := e.c.Put(context.Background(), content.PutInput{
		SiteID: e.site.ID, Type: "pages.page", Locale: "en", Slug: slug, Status: "published",
		Fields: json.RawMessage(`{"title":"Plans","description":"What it costs"}`), Blocks: bs,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (e env) get(path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "s.localhost"
	rec := httptest.NewRecorder()
	e.app.Handler().ServeHTTP(rec, req)
	return rec
}

func pricing(names ...string) blocks.Block {
	plans := make([]map[string]string, len(names))
	for i, n := range names {
		plans[i] = map[string]string{"name": n, "price": "$" + n}
	}
	data, _ := json.Marshal(map[string]any{"plans": plans})
	return blocks.Block{Type: "starter-pricing", Data: data}
}

func TestStarterLoads(t *testing.T) {
	e := newEnv(t)
	if _, ok := e.b.SchemasFor("starter")["starter-pricing"]; !ok {
		t.Fatal("starter-pricing is no block type of a starter site")
	}
	if _, ok := e.b.SchemasFor("default")["starter-pricing"]; ok {
		t.Error("starter-pricing is a block type of a default site")
	}
	e.put(t, "plans",
		blocks.Block{Type: "hero", Data: json.RawMessage(`{"title":"Pick a plan"}`)},
		pricing("Free", "Pro", "Team"))
	rec := e.get("/plans")
	body := rec.Body.String()
	if rec.Code != 200 {
		t.Fatalf("GET /plans = %d %s", rec.Code, body)
	}
	for _, want := range []string{
		`class="pricing" style="--cols:3"`, // the prepare step counted the plans
		"<h3 class=\"plan-name\">Pro</h3>",
		`<body class="layout-wide">`,                 // layout default
		`--accent:#5E43B5`,                           // accent default
		`--accent-ink:#ffffff`,                       // derived from the accent
		`class="site-band"`,                          // the header band
		`<title>Plans — Starter site</title>`,        // seo/head
		`<meta property="og:title" content="Plans">`, // seo is required, so its head is always there
		`Pick a plan`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if strings.Count(body, "<h1") != 1 {
		t.Errorf("want one h1 (the hero brings it):\n%s", body)
	}
	// The page goes through the frame now: one main area, one footer, the header band before it.
	if strings.Count(body, "<main>") != 1 || strings.Count(body, "</main>") != 1 || strings.Count(body, `class="site-footer"`) != 1 {
		t.Errorf("want one <main> and one footer:\n%s", body)
	}
	wantOrder(t, body, `class="site-band"`, "<main>", "Pick a plan", "</main>", `class="site-footer"`, "</html>")
}

func TestStarterSettings(t *testing.T) {
	e := newEnv(t)
	_, err := e.db.ExecContext(context.Background(),
		`INSERT INTO core_settings (site_id, grp, value, updated_at) VALUES (?, 'theme_starter', ?, '2026-11-20 10:00')`,
		e.site.ID, `{"accent":"#FFEB3B","layout":"narrow"}`)
	if err != nil {
		t.Fatal(err)
	}
	e.put(t, "plans", pricing("One"))
	body := e.get("/plans").Body.String()
	for _, want := range []string{`<body class="layout-narrow">`, `--accent:#FFEB3B`, `--accent-ink:#111111`, `<h1 class="page-title">Plans</h1>`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
}

func TestStarterNeedsSeo(t *testing.T) {
	b := blocks.New()
	c := content.New(b)
	cfg := config.Config{Addr: "127.0.0.1:0", DataDir: t.TempDir()}
	_, err := app.New(context.Background(), cfg, b, c, pages.New(c), New())
	if err == nil || !strings.Contains(err.Error(), `needs module "seo"`) {
		t.Fatalf("err = %v, want the missing seo named", err)
	}
}

func TestStarterPages404(t *testing.T) {
	e := newEnv(t)
	rec := e.get("/nothing")
	if body := rec.Body.String(); rec.Code != 404 || !strings.Contains(body, "Page not found") || !strings.Contains(body, `class="site-band"`) {
		t.Fatalf("GET /nothing = %d %s", rec.Code, body)
	}
}

// The home link of the layout and the 404 follows the site's URL mode.
func TestStarterHomeLinkPrefixed(t *testing.T) {
	e := newEnv(t)
	siteLink := `<a class="site-name" href="/">`
	if body := e.get("/nothing").Body.String(); !strings.Contains(body, siteLink) || !strings.Contains(body, `<p><a href="/">`) {
		t.Errorf("unprefixed home links want /:\n%s", body)
	}
	if err := e.app.Sites().SetURLMode(context.Background(), e.site.ID, site.URLPrefixed); err != nil {
		t.Fatal(err)
	}
	// A path of its own: a 404 the render cache holds for "/nothing" is not rebuilt on a mode switch here.
	body := e.get("/en/missing").Body.String()
	if !strings.Contains(body, `<a class="site-name" href="/en/">`) || !strings.Contains(body, `<p><a href="/en/">`) {
		t.Errorf("prefixed home links want /en/:\n%s", body)
	}
}

func TestStarterStartersValid(t *testing.T) {
	e := newEnv(t)
	files := New().Files()
	names, err := fs.Glob(files, "starters/*.json")
	if err != nil || len(names) != 1 || names[0] != "starters/pricing-page.json" {
		t.Fatalf("starters = %v (%v)", names, err)
	}
	raw, err := fs.ReadFile(files, names[0])
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Label  string         `json:"label"`
		Type   string         `json:"type"`
		Blocks []blocks.Block `json:"blocks"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if s.Label == "" || s.Type != "pages.page" || len(s.Blocks) == 0 {
		t.Fatalf("starter = %+v", s)
	}
	if err := e.b.Validate("starter", s.Blocks); err != nil {
		t.Error(err)
	}
	var has bool
	for _, b := range s.Blocks {
		has = has || b.Type == "starter-pricing"
	}
	if !has {
		t.Error("the starter does not use the theme block")
	}
}

func TestPreparePricing(t *testing.T) {
	got, err := preparePricing(context.Background(), map[string]any{"plans": []any{"a", "b"}})
	if err != nil || got["cols"] != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	got, err = preparePricing(context.Background(), map[string]any{})
	if err != nil || got["cols"] != 0 {
		t.Fatalf("no plans: %v, %v", got, err)
	}
}

func TestDeriveInk(t *testing.T) {
	for accent, want := range map[string]string{
		"#5E43B5": "#ffffff", "#000000": "#ffffff", "#FFEB3B": "#111111", "#ffffff": "#111111",
		"": "#ffffff", "red": "#ffffff", "#12345": "#ffffff",
	} {
		if got := derive(map[string]any{"accent": accent})["accentInk"]; got != want {
			t.Errorf("accentInk(%q) = %v, want %v", accent, got, want)
		}
	}
	if got := derive(map[string]any{})["accentInk"]; got != "#ffffff" {
		t.Errorf("no accent: %v", got)
	}
}

// ---- the frame, the blog pages and the latest-posts block ----

const (
	postType   = "blog.post"
	authorType = "blog.author"
	catType    = "taxonomy.blog_categories"
	tagType    = "taxonomy.blog_tags"
)

type entry struct {
	ID      string `json:"id"`
	DocID   string `json:"docId"`
	Version string `json:"version"`
}

type fields map[string]any

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var v T
	if rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

func (e env) entries(typ string) string {
	return fmt.Sprintf("/sites/%d/collections/%s/entries", e.site.ID, typ)
}

// live creates and publishes an entry of typ in the default language (en).
func (e env) live(t *testing.T, typ, slug string, f fields, bs ...any) entry {
	t.Helper()
	body := map[string]any{"slug": slug, "fields": f}
	if len(bs) > 0 {
		body["blocks"] = bs
	}
	x := decode[entry](t, e.api("POST", e.entries(typ), body), 201)
	return decode[entry](t, e.api("POST", e.entries(typ)+"/"+x.ID+"/publish", map[string]any{"version": x.Version}), 200)
}

// translate adds a published row of x in locale.
func (e env) translate(t *testing.T, typ string, x entry, locale, slug string, f fields, bs ...any) entry {
	t.Helper()
	tr := decode[entry](t, e.api("POST", e.entries(typ)+"/"+x.ID+"/translations", map[string]any{"locale": locale, "mode": "empty"}), 201)
	body := map[string]any{"slug": slug, "fields": f, "version": tr.Version}
	if len(bs) > 0 {
		body["blocks"] = bs
	}
	tr = decode[entry](t, e.api("PUT", e.entries(typ)+"/"+tr.ID, body), 200)
	return decode[entry](t, e.api("POST", e.entries(typ)+"/"+tr.ID+"/publish", map[string]any{"version": tr.Version}), 200)
}

// file stores a w×h PNG file row of the site and returns its media value.
func (e env) file(t *testing.T, pid string, w, h int, alt string) map[string]any {
	t.Helper()
	if _, err := e.db.ExecContext(context.Background(), `INSERT INTO core_media (pid, site_id, kind, mime, name, size, sha256, storage_key,
		width, height, created_at, updated_at) VALUES (?, ?, 'image', 'image/png', 'f.png', 1, ?, 'k', ?, ?, '2026-11-18T00:00:00Z', '2026-11-18T00:00:00Z')`,
		pid, e.site.ID, "sha-"+pid, w, h); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"id": pid, "alt": alt}
}

func (e env) setting(t *testing.T, grp string, value any) {
	t.Helper()
	if rec := e.api("PUT", fmt.Sprintf("/sites/%d/settings/%s", e.site.ID, grp), value); rec.Code != http.StatusOK {
		t.Fatalf("save settings %s = %d: %s", grp, rec.Code, rec.Body)
	}
}

func para(text string) map[string]any {
	return map[string]any{"type": "paragraph", "data": map[string]any{"spans": []any{map[string]any{"text": text}}}}
}

func words(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }

// body is the body of a 200 answer to GET path.
func (e env) body(t *testing.T, path string) string {
	t.Helper()
	rec := e.get(path)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d:\n%s", path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func wantIn(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("want %q in:\n%s", w, s)
		}
	}
}

func wantNotIn(t *testing.T, s string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(s, b) {
			t.Errorf("unwanted %q in:\n%s", b, s)
		}
	}
}

// wantOrder checks that the parts appear in s in this order.
func wantOrder(t *testing.T, s string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(s[at:], p)
		if i < 0 {
			t.Errorf("want %q after offset %d (order %q) in:\n%s", p, at, parts, s)
			return
		}
		at += i + len(p)
	}
}

// wantFramed checks a page is printed inside starter's frame: the document, the header band, one main area that holds
// the page's content, the footer.
func wantFramed(t *testing.T, page, content string) {
	t.Helper()
	if strings.Count(page, "<main>") != 1 || strings.Count(page, "</main>") != 1 || strings.Count(page, "<!doctype html>") != 1 {
		t.Errorf("want one document with one <main>:\n%s", page)
	}
	wantIn(t, page, `<body class="layout-wide">`, `--accent:#5E43B5`)
	wantOrder(t, page, "<!doctype html>", "</head>", `class="site-band"`, "<main>", content, "</main>",
		`class="site-footer"`, "</html>")
}

// blogSite is a small blog: nested categories, a tag, an author, three posts (one with a cover, related posts and
// a uk row), a pages entry "blog" with an intro, and a page with a latest-posts block.
type blogSite struct{ top, sub, tag, author, first, second, third entry }

func (e env) blogSite(t *testing.T) blogSite {
	t.Helper()
	var s blogSite
	s.top = e.live(t, catType, "tutorials", fields{"title": "Tutorials", "description": "Step by step"})
	e.translate(t, catType, s.top, "uk", "posibnyky", fields{"title": "Посібники"})
	s.sub = e.live(t, catType, "go", fields{"title": "Go"})
	if err := e.tax.Move(t.Context(), e.site.ID, "blog_categories", s.sub.DocID, s.top.DocID, 0); err != nil {
		t.Fatal(err)
	}
	s.tag = e.live(t, tagType, "generics", fields{"title": "Generics"})
	s.author = e.live(t, authorType, "ivan", fields{"title": "Ivan", "role": "Developer", "bio": "Writes about Go.",
		"photo": e.file(t, "0a0a0a0a0a0a", 400, 400, "Ivan"), "links": []any{map[string]any{"label": "Site", "url": "https://example.test/"}}})
	cover := e.file(t, "0b0b0b0b0b0b", 1600, 1000, "A cover")
	s.third = e.live(t, postType, "third", fields{"title": "Third", "date": "2026-03-01T10:00:00Z", "category": []string{s.top.DocID}})
	s.second = e.live(t, postType, "second", fields{"title": "Second", "summary": "The second post", "date": "2026-03-02T10:00:00Z",
		"category": []string{s.sub.DocID}, "tags": []string{s.tag.DocID}, "author": s.author.DocID})
	s.first = e.live(t, postType, "first", fields{"title": "First", "summary": "The first post", "date": "2026-03-03T10:00:00Z",
		"category": []string{s.sub.DocID}, "tags": []string{s.tag.DocID}, "author": s.author.DocID, "cover": cover,
		"related": []string{s.second.DocID}}, para(words(450)))
	e.translate(t, postType, s.first, "uk", "persha", fields{"title": "Перша", "date": "2026-03-03T10:00:00Z", "tags": []string{s.tag.DocID}}, para(words(150)))
	e.live(t, "pages.page", "blog", fields{"title": "The blog"}, map[string]any{"type": "paragraph", "data": map[string]any{
		"spans": []any{map[string]any{"text": "Notes on Go."}}}})
	return s
}

// Every blog page sits in starter's frame (the header band, one main area, the footer) and carries the blog classes
// the stylesheet styles; the feed has the category tree aside, a post the cover, meta line, tags, author card and
// related cards, and the pages of a term and an author their own parts.
func TestStarterBlogPages(t *testing.T) {
	e := newEnv(t)
	e.blogSite(t)
	e.setting(t, "blog", map[string]any{"perPage": 2})

	feed := e.body(t, "/blog")
	wantFramed(t, feed, `class="blog-feed has-tree"`)
	wantIn(t, feed, `<h1 class="page-title">The blog</h1>`, "Notes on Go.</p>", `<link rel="alternate" type="application/rss+xml"`, `class="post-list"`, `class="post-card"`,
		`<h2 class="post-card-title"><a href="/blog/first">First</a></h2>`, `/_media/0b0b0b0b0b0b/`,
		`class="category-tree"`, `Categories</h2>`, `<li style="--depth:0"><a href="/blog/category/tutorials">Tutorials</a>`,
		`<li style="--depth:1"><a href="/blog/category/go">Go</a>`, `class="category-count">`,
		`class="pager"`, `rel="next" href="/blog/page/2"`, `class="lang-switch"`)
	wantNotIn(t, feed, `<h1 class="page-title">The blog</h1>`+"\n"+`<h1`)
	page2 := e.body(t, "/blog/page/2")
	wantFramed(t, page2, `class="blog-feed has-tree"`)
	wantIn(t, page2, `<h1 class="page-title">The blog</h1>`, `rel="prev" href="/blog"`)
	wantNotIn(t, page2, "Notes on Go.</p>") // the intro is on page 1 only

	post := e.body(t, "/blog/first")
	wantFramed(t, post, `class="post"`)
	wantOrder(t, post, `class="post"`, `class="post-cover page-cover"`, `<h1 class="page-title">First</h1>`, `class="post-meta"`,
		`class="post-summary"`, "word word", `class="post-tags"`, `class="author-card"`, `class="post-related"`)
	wantIn(t, post, `datetime="2026-03-03T10:00:00Z">2026-03-03</time>`, "3 min read",
		`<a href="/blog/category/tutorials">Tutorials</a> › <a href="/blog/category/go">Go</a>`,
		`<a href="/blog/tag/generics">Generics</a>`, `<a href="/blog/author/ivan">Ivan</a>`, "Developer", "/_media/0a0a0a0a0a0a/",
		`<h2>Related posts</h2>`, `<h3 class="post-card-title"><a href="/blog/second">Second</a></h3>`,
		`<meta property="og:type" content="article">`, `application/ld+json`)
	wantIn(t, e.body(t, "/uk/blog/persha"), `<h1 class="page-title">Перша</h1>`, "1 хв читання")

	tag := e.body(t, "/blog/tag/generics")
	wantFramed(t, tag, `class="blog-term blog-tag"`)
	wantIn(t, tag, `<h1 class="page-title">Generics</h1>`, `class="post-card"`)

	cat := e.body(t, "/blog/category/tutorials")
	wantFramed(t, cat, `class="blog-term blog-category has-tree"`)
	wantIn(t, cat, `<h1 class="page-title">Tutorials</h1>`, `class="term-description">Step by step`, `class="term-children"`,
		`<a href="/blog/category/go">Go</a>`, `class="pager"`)
	// The category tree is beside the posts and marks the page's own category.
	wantIn(t, cat, `class="category-tree"`, `<li style="--depth:0"><a href="/blog/category/tutorials" aria-current="page">Tutorials</a>`,
		`<li style="--depth:1"><a href="/blog/category/go">Go</a>`)
	wantNotIn(t, cat, `href="/blog/category/go" aria-current`)
	sub := e.body(t, "/blog/category/go")
	wantIn(t, sub, `class="term-crumbs"`, `<a href="/blog/category/tutorials">Tutorials</a> ›`,
		`<li style="--depth:1"><a href="/blog/category/go" aria-current="page">Go</a>`, `<li style="--depth:0"><a href="/blog/category/tutorials">Tutorials</a>`)
	wantOrder(t, sub, `class="blog-term-main"`, `class="post-card"`, `class="category-tree"`)
	wantNotIn(t, feed, `aria-current="page">Tutorials`) // no category is the feed's own
	wantNotIn(t, tag, `category-tree`, `has-tree`)      // a tag page has no tree
	wantIn(t, e.body(t, "/uk/blog/category/posibnyky"), `<li style="--depth:0"><a href="/uk/blog/category/posibnyky" aria-current="page">Посібники</a>`,
		`<li style="--depth:1">Go`)

	author := e.body(t, "/blog/author/ivan")
	wantFramed(t, author, `class="blog-author"`)
	wantIn(t, author, `class="author-photo"`, `<h1 class="author-name page-title">Ivan</h1>`, `class="author-role">Developer`,
		`class="author-bio">Writes about Go.`, `<a href="https://example.test/" rel="me">Site</a>`, `class="post-card"`)
}

// A blog with no posts shows its empty state inside the frame; a term or an author with no posts the same.
func TestStarterBlogEmpty(t *testing.T) {
	e := newEnv(t)
	feed := e.body(t, "/blog")
	wantFramed(t, feed, `class="blog-feed"`)
	wantIn(t, feed, `<h1 class="page-title">Blog</h1>`, `<p class="blog-empty">No posts yet.</p>`)
	wantNotIn(t, feed, `class="category-tree"`, `has-tree`)
	e.live(t, tagType, "lonely", fields{"title": "Lonely"})
	empty := e.body(t, "/blog/tag/lonely")
	wantFramed(t, empty, `class="blog-term blog-tag"`)
	wantIn(t, empty, `class="blog-empty"`, `<meta name="robots" content="noindex">`)
}

// A tag, a category or an author with no uk row shows its title as plain text on the uk page, no link.
func TestStarterBlogUntranslated(t *testing.T) {
	e := newEnv(t)
	e.blogSite(t)
	uk := e.body(t, "/uk/blog/persha")
	wantIn(t, uk, `<a href="/uk/blog/category/posibnyky">Посібники</a> › Go</span>`, "<li>Generics</li>", `<p class="author-name">Ivan</p>`)
	wantNotIn(t, uk, `/blog/category/go`, `/blog/tag/generics`, `/blog/author/ivan`)
	feed := e.body(t, "/uk/blog")
	wantIn(t, feed, `<li style="--depth:0"><a href="/uk/blog/category/posibnyky">Посібники</a>`, `<li style="--depth:1">Go`)
}

// The latest-posts block is styled by the stylesheet and nothing else: its markup stays the module's, on a page of
// the theme, and prints nothing for a filter without posts.
func TestStarterLatestPostsBlock(t *testing.T) {
	e := newEnv(t)
	e.blogSite(t)
	e.live(t, "pages.page", "news", fields{"title": "News"}, map[string]any{"type": "latest-posts",
		"data": map[string]any{"title": "Fresh", "count": 2}})
	page := e.body(t, "/news")
	wantFramed(t, page, `class="latest-posts"`)
	wantIn(t, page, `<h2 class="latest-posts-title">Fresh</h2>`, `<h3 class="post-card-title"><a href="/blog/first">First</a></h3>`,
		`class="latest-posts-more"><a href="/blog">All posts</a>`)
	e.live(t, "pages.page", "quiet", fields{"title": "Quiet"}, map[string]any{"type": "latest-posts",
		"data": map[string]any{"title": "Nothing", "tag": []string{e.live(t, tagType, "unused", fields{"title": "Unused"}).DocID}}})
	wantNotIn(t, e.body(t, "/quiet"), "latest-posts", ">Nothing<")
}

// Without taxonomy and blog starter still works: its pages render and /blog is not a page.
func TestStarterWithoutBlog(t *testing.T) {
	e := newEnvWith(t, false)
	e.put(t, "plans", pricing("Free"))
	body := e.get("/plans").Body.String()
	wantIn(t, body, `class="site-band"`, `class="site-footer"`, `<h1 class="page-title">Plans</h1>`)
	if rec := e.get("/blog"); rec.Code != 404 {
		t.Errorf("GET /blog = %d, want 404", rec.Code)
	}
}

// The manifest names the blog, taxonomy and organization as optional modules, and the stylesheet styles every class the blog
// reference documents.
func TestStarterManifestAndStyles(t *testing.T) {
	files := New().Files()
	raw, err := fs.ReadFile(files, "theme.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Version  string
		Optional map[string]string
		Requires struct{ Modules map[string]string }
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != "0.1.8" || m.Optional["blog"] != "^0.1" || m.Optional["taxonomy"] != "^0.2" || m.Optional["organization"] != "^0.1" ||
		m.Requires.Modules["seo"] == "" {
		t.Errorf("manifest = %+v", m)
	}
	css, err := fs.ReadFile(files, "assets/css/site.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range []string{"blog-feed", "blog-term", "blog-author", "term-crumbs", "term-description", "term-children",
		"author-profile", "author-photo", "author-name", "author-role", "author-bio", "author-links", "post", "post-cover", "post-summary",
		"post-meta", "post-tags", "author-card", "post-related", "post-list", "post-card", "post-card-cover", "post-card-title",
		"post-card-summary", "blog-empty", "pager", "pager-page", "latest-posts", "latest-posts-title", "latest-posts-more",
		"category-tree", "category-count", "site-org"} {
		if !strings.Contains(string(css), "."+class) {
			t.Errorf("site.css does not style .%s", class)
		}
	}
}

// Both languages have the same strings.
func TestStarterStringsInStep(t *testing.T) {
	files := New().Files()
	read := func(loc string) map[string]any {
		raw, err := fs.ReadFile(files, "i18n/"+loc+".json")
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	en, uk := read("en"), read("uk")
	for k := range en {
		if _, ok := uk[k]; !ok {
			t.Errorf("uk lacks %q", k)
		}
	}
	for k := range uk {
		if _, ok := en[k]; !ok {
			t.Errorf("en lacks %q", k)
		}
	}
	if en["categories.title"] == nil {
		t.Error("no categories.title")
	}
}

// Theme check finds no error in starter, with and without blog; its field check included. A theme copied from
// starter keeps this test.
func TestStarterThemeCheck(t *testing.T) {
	for _, withBlog := range []bool{false, true} {
		themetest.Check(t, newEnvWith(t, withBlog).app, "starter")
	}
	themetest.Check(t, newEnvOrg(t).app, "starter")
}

// rawSetting stores a settings group of the site before its first page is served (no cache to drop yet); an env
// without the blog has no admin caller for setting.
func (e env) rawSetting(t *testing.T, grp, value string) {
	t.Helper()
	if _, err := e.db.ExecContext(context.Background(), `INSERT INTO core_settings (site_id, grp, value, updated_at)
		VALUES (?, ?, ?, '2026-12-24T10:00:00Z')`, e.site.ID, grp, value); err != nil {
		t.Fatal(err)
	}
}

// With the organization module and an organization publisher, the footer shows the first location's address, phone
// and hours; without it, nothing of the kind.
func TestFooterOrganization(t *testing.T) {
	e := newEnvOrg(t)
	e.rawSetting(t, "seo", `{"publisher":"organization"}`)
	e.rawSetting(t, "organization", `{"locations":[{"key":"main","street":{"en":"1 Main St"},"city":{"en":"Kyiv"},
		"phones":[{"number":"+380 44 000 00 00"}],"hours":[{"days":["mo","tu","we","th","fr"],"opens":"09:00","closes":"18:00"}]}]}`)
	e.put(t, "plans", pricing("Free"))
	body := e.get("/plans").Body.String()
	footer := body[strings.Index(body, `class="site-footer"`):]
	wantIn(t, footer, `class="site-org"`, `<address>1 Main St, Kyiv</address>`, `href="tel:&#43;380440000000"`, `Mon–Fri 09:00–18:00`, `Sat–Sun Closed`)

	// The theme supports the module's Contacts block.
	e.put(t, "contacts", blocks.Block{Type: "org-contacts", Data: json.RawMessage(`{"heading":"Find us"}`)})
	wantIn(t, e.get("/contacts").Body.String(), `<section class="org-contacts">`, `<h2>Find us</h2>`)

	plain := newEnvWith(t, false)
	plain.put(t, "plans", pricing("Free"))
	if b := plain.get("/plans").Body.String(); strings.Contains(b, "site-org") {
		t.Errorf("footer without the module:\n%s", b)
	}
}

// The preview's marks: a click on a text of the theme's own templates goes to its field.
func TestStarterPreviewMarks(t *testing.T) {
	e := newEnv(t)
	check := func(typ, slug, path, fields string, data json.RawMessage, want ...string) {
		t.Helper()
		var bs []blocks.Block
		if data != nil {
			bs = append(bs, blocks.Block{Type: "starter-pricing", Data: data})
		}
		en, err := e.c.Put(context.Background(), content.PutInput{SiteID: e.site.ID, Type: typ, Locale: "en", Slug: slug,
			Status: "published", Fields: json.RawMessage(fields), Blocks: bs})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := preview.NewStore(e.db, time.Now).Create(context.Background(), e.site.ID, typ, en.ID, preview.KindPanel, time.Hour, 0, false)
		if err != nil {
			t.Fatal(err)
		}
		marks := themetest.CheckMarks(t, e.body(t, path), e.body(t, "/_preview/"+raw), json.RawMessage(fields), data)
		if !slices.Equal(marks, want) {
			t.Errorf("%s: marks %q, want %q", path, marks, want)
		}
	}
	check("pages.page", "plans", "/plans", `{"title":"Plans"}`, json.RawMessage(`{"plans":[{"name":"One","price":"$1"},{"name":"Two","price":"$2","note":"N"}]}`),
		"/title", "/plans/0/name", "/plans/0/price", "/plans/1/name", "/plans/1/price", "/plans/1/note")
	check("blog.post", "hello", "/blog/hello", `{"title":"Hello","summary":"Short"}`, nil, "/title", "/summary")
	check("blog.author", "ann", "/blog/author/ann", `{"title":"Ann","role":"Editor","bio":"Writes"}`, nil, "/title", "/role", "/bio")
}
