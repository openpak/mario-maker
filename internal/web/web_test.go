package web_test

import (
	"context"
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/openpak/mario-maker/internal/auth"
	"github.com/openpak/mario-maker/internal/fakeupstream"
	"github.com/openpak/mario-maker/internal/model"
	"github.com/openpak/mario-maker/internal/store"
	"github.com/openpak/mario-maker/internal/syncer"
	"github.com/openpak/mario-maker/internal/testutil"
	"github.com/openpak/mario-maker/internal/upstream"
	"github.com/openpak/mario-maker/internal/web"
)

func newServer(t *testing.T, st *store.Store, ups map[string]*upstream.Client, au *auth.Auth, cacheDir string) http.Handler {
	t.Helper()
	s, err := web.New(web.Config{Store: st, Upstream: ups, Auth: au, WebsiteURL: "https://openpak.example", CacheDir: cacheDir,
		Log: slog.New(slog.DiscardHandler), PublicURL: "https://courses.example"})
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func get(h http.Handler, path string, hdr ...string) (int, string, http.Header) {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String(), rec.Header()
}

func TestPagesEmpty(t *testing.T) {
	h := newServer(t, testutil.DB(t), nil, nil, "")
	for path, want := range map[string]string{
		"/":                          "No courses yet",
		"/?game=smm2":                "No courses yet",
		"/browse":                    "No courses to show yet",
		"/browse?q=zzz&sort=stars":   "No course matches",
		"/browse?page=99&sort=bogus": "0 courses",
	} {
		code, body, _ := get(h, path)
		if code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d, missing %q", path, code, want)
		}
		if !strings.Contains(body, "not affiliated with") || !strings.Contains(body, "maker codes shown here are OpenPak's own") {
			t.Errorf("%s: footer notice missing", path)
		}
	}
	for _, path := range []string{"/course/smm1/NOPE", "/course/zzz/x", "/maker/smm2/nobody", "/course/smm1/bad%20id", "/thumb/smm1/NOPE.jpg"} {
		if code, _, _ := get(h, path); code != 404 {
			t.Errorf("%s: %d, want 404", path, code)
		}
	}
	if code, body, _ := get(h, "/healthz"); code != 200 || !strings.Contains(body, `"ok":true`) {
		t.Errorf("healthz: %d %s", code, body)
	}
	if code, body, _ := get(h, "/static/site.css"); code != 200 || !strings.Contains(body, "--cursor") {
		t.Errorf("css: %d", code)
	}
	if code, _, _ := get(h, "/static/fonts/mplus-rounded-700.woff2"); code != 200 {
		t.Errorf("font: %d", code)
	}
}

func populate(t *testing.T, st *store.Store) {
	t.Helper()
	now := time.Now().UTC()
	err := st.UpsertCourses(context.Background(), []model.Course{
		{Game: "smm1", ID: "0123456789ABCDEF", DataID: "7", Name: "Sky <Castle>", Description: "climb & jump", MakerID: "M1", MakerName: "Mia", Style: "smb1", Theme: "castle", Difficulty: "hard",
			Tags: []string{"speedrun", "castle"}, Created: now.Add(-time.Hour), Updated: now, Stars: 1234, Plays: 99, Clears: 5, Attempts: 20, HasThumbnail: true},
		{Game: "smm2", ID: "ABC-DEF-GH1", Created: now},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		_ = st.UpsertCourses(context.Background(), []model.Course{{Game: "smm1", ID: "PAGE" + strings.Repeat("0", 3) + string(rune('A'+i/26)) + string(rune('A'+i%26)), Name: "Filler course", MakerID: "M1", Created: now.Add(-time.Duration(i+2) * time.Hour)}})
	}
	_ = st.UpsertMakers(context.Background(), []model.Maker{{Game: "smm1", ID: "M1", Name: "Mia", Courses: 31, Stars: 1234, Plays: 99, Created: now}})
}

func TestPagesPopulated(t *testing.T) {
	st := testutil.DB(t)
	populate(t, st)
	h := newServer(t, st, nil, nil, "")

	code, body, _ := get(h, "/")
	if code != 200 || !strings.Contains(body, "Newest") || !strings.Contains(body, "Most starred") || !strings.Contains(body, "Most played") ||
		!strings.Contains(body, "/course/smm1/0123456789ABCDEF") || !strings.Contains(body, "SMM2 · Switch") {
		t.Errorf("home: %d", code)
	}
	if strings.Contains(body, "<Castle>") || !strings.Contains(body, "Sky &lt;Castle&gt;") {
		t.Error("course name not escaped")
	}

	code, body, _ = get(h, "/course/smm1/0123456789ABCDEF?reported=1")
	for _, want := range []string{"Sky &lt;Castle&gt;", `<code class="copy"`, "0123456789ABCDEF", "1,234", "/maker/smm1/M1", "speedrun", "Hard", "25.0%",
		`og:description" content="Super Mario Maker (Wii U) · 0123456789ABCDEF · By Mia — climb &amp; jump"`,
		`og:url" content="https://courses.example/course/smm1/0123456789ABCDEF"`,
		`class="row share-actions"`, `href="https://community.openpak.org/channels/@me"`,
		"Super Mario Maker (Wii U) · 0123456789ABCDEF\n“Sky Castle” by Mia\nhttps://courses.example/course/smm1/0123456789ABCDEF</textarea>",
		`og:image" content="https://courses.example/preview/smm1/0123456789ABCDEF?v=`, `og:title`, `rel="canonical"`} {
		if !strings.Contains(body, want) {
			t.Errorf("course page missing %q", want)
		}
	}
	if code != 200 {
		t.Errorf("course: %d", code)
	}
	// A course with nothing but an id still renders.
	code, body, _ = get(h, "/course/smm2/ABC-DEF-GH1")
	for _, want := range []string{"Untitled course", "unknown maker", "No thumbnail", "Super Mario Maker 2 (Switch) · ABC-DEF-GH1 · By an unknown maker", "/static/share.js?"} {
		if code != 200 || !strings.Contains(body, want) {
			t.Errorf("bare course: %d, missing %q", code, want)
		}
	}

	code, body, _ = get(h, "/maker/smm1/M1")
	if code != 200 || !strings.Contains(body, "Mia") || !strings.Contains(body, "Stars received") || !strings.Contains(body, "/course/smm1/0123456789ABCDEF") {
		t.Errorf("maker: %d", code)
	}

	// Search, filters, pagination.
	if _, body, _ = get(h, "/browse?q=castle"); !strings.Contains(body, "1 course matching") {
		t.Error("search for castle")
	}
	if _, body, _ = get(h, "/browse?q=abc-def-gh1&game=smm2"); !strings.Contains(body, "/course/smm2/ABC-DEF-GH1") {
		t.Error("search by course id")
	}
	_, body, _ = get(h, "/browse?game=smm1&sort=stars")
	if !strings.Contains(body, "Page 1 of 2") || !strings.Contains(body, `rel="next" href="/browse?game=smm1&amp;page=2&amp;sort=stars"`) {
		t.Errorf("pager: %s", body[strings.Index(body, `class="pager"`):][:400])
	}
	_, body, _ = get(h, "/browse?game=smm1&sort=stars&page=2")
	if !strings.Contains(body, "Page 2 of 2") || !strings.Contains(body, `rel="prev"`) {
		t.Error("page 2")
	}
}

func TestThumbProxy(t *testing.T) {
	st := testutil.DB(t)
	populate(t, st)
	f := fakeupstream.New("k")
	f.Set(fakeupstream.Course{ID: "0123456789ABCDEF", HasThumbnail: true})
	ts := httptest.NewServer(f)
	defer ts.Close()
	ups := map[string]*upstream.Client{"smm1": upstream.New("smm1", ts.URL, "k")}
	dir := t.TempDir()
	h := newServer(t, st, ups, nil, dir)

	code, body, hd := get(h, "/thumb/smm1/0123456789ABCDEF.jpg")
	if code != 200 || hd.Get("Content-Type") != "image/jpeg" || len(body) < 100 || !strings.HasPrefix(body, "\xff\xd8") {
		t.Fatalf("thumb: %d %q", code, hd.Get("Content-Type"))
	}
	etag := hd.Get("ETag")
	if code, _, _ := get(h, "/thumb/smm1/0123456789ABCDEF.jpg", "If-None-Match", etag); code != http.StatusNotModified {
		t.Errorf("etag: %d", code)
	}
	get(h, "/thumb/smm1/0123456789ABCDEF.jpg")
	if _, n := f.Counters(); n != 1 {
		t.Errorf("memory cache: %d upstream fetches, want 1", n)
	}
	// A new server process finds the file on disk.
	h2 := newServer(t, st, ups, nil, dir)
	if code, _, _ := get(h2, "/thumb/smm1/0123456789ABCDEF.jpg"); code != 200 {
		t.Error("disk cache")
	}
	if _, n := f.Counters(); n != 1 {
		t.Errorf("disk cache: %d upstream fetches, want 1", n)
	}
	const preview = "/preview/smm1/0123456789ABCDEF?v=1"
	if code, _, headers := get(h2, preview); code != 200 || headers.Get("Cache-Control") != "private, no-cache, must-revalidate" || headers.Get("Cloudflare-CDN-Cache-Control") != "no-store" {
		t.Fatalf("preview: %d %v", code, headers)
	}
	if err := st.SoftDelete(context.Background(), "smm1", "0123456789ABCDEF"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{preview, "/thumb/smm1/0123456789ABCDEF.jpg"} {
		if code, _, headers := get(h2, path, "If-None-Match", etag); code != 404 || !strings.Contains(headers.Get("Cache-Control"), "no-store") {
			t.Fatalf("deleted thumbnail: %d %v", code, headers)
		}
	}
	// Not proxied: unknown course, course flagged without thumbnail, game with no upstream, bad names, no suffix.
	for _, p := range []string{"/thumb/smm1/NOPE.jpg", "/thumb/smm2/ABC-DEF-GH1.jpg", "/thumb/smm1/0123456789ABCDEF", "/thumb/smm1/..%2f..%2fx.jpg", "/thumb/xx/a.jpg"} {
		if code, _, _ := get(h, p); code != 404 {
			t.Errorf("%s: %d, want 404", p, code)
		}
	}
	// Upstream error maps to 502 and is not cached.
	ts.Close()
	st2 := testutil.DB(t)
	populate(t, st2)
	if code, _, _ := get(newServer(t, st2, ups, nil, ""), "/thumb/smm1/0123456789ABCDEF.jpg"); code != http.StatusBadGateway {
		t.Errorf("upstream down: %d, want 502", code)
	}
}

func TestSignInDisplay(t *testing.T) {
	au := auth.New(auth.Config{PublicURL: "https://maker.test", InternalURL: "http://unused.test", Secret: "s", SessionKey: strings.Repeat("k", 32)})
	st := testutil.DB(t)
	h := newServer(t, st, nil, au, "")

	// Signed out: the same Sign in button as openpak.org, pointing at this site's own login route, and no form of its own.
	_, body, _ := get(h, "/browse")
	if !strings.Contains(body, `class="btn ghost" href="/auth/login?next=%2fbrowse"`) || strings.Contains(body, "Tobi") || strings.Contains(body, "openpak.example/login") {
		t.Error("anonymous header")
	}
	if strings.Contains(body, `type="password"`) || strings.Contains(body, `action="/auth`) || strings.Contains(body, `action="/login`) {
		t.Error("the site must have no sign-in form")
	}
	// Signed in: Sign out link and the account chip carrying the name.
	cookie := au.SessionCookie(auth.User{ID: "a1", DisplayName: "Tobi"}).String()
	_, body, hd := get(h, "/", "Cookie", cookie)
	if !strings.Contains(body, `href="/auth/logout"`) || !strings.Contains(body, `class="avatar-btn"`) || !strings.Contains(body, `title="Tobi"`) ||
		strings.Contains(body, ">Sign in<") || !strings.Contains(hd.Get("Cache-Control"), "no-store") {
		t.Error("signed-in header")
	}
	if _, body, _ := get(h, "/", "Cookie", auth.CookieName+"=forged"); strings.Contains(body, "Tobi") || !strings.Contains(body, "Sign in") {
		t.Error("forged session shown as signed in")
	}
	if !strings.Contains(body, "Part of the OpenPak network") {
		t.Error("footer line missing")
	}
	// Disabled: no sign-in UI and no auth routes.
	h2 := newServer(t, st, nil, nil, "")
	if _, body, _ := get(h2, "/"); strings.Contains(body, "Sign in") {
		t.Error("sign-in shown while disabled")
	}
	if code, _, _ := get(h2, "/auth/login"); code != 404 {
		t.Errorf("/auth/login while disabled: %d", code)
	}
}

func TestBrowseFilters(t *testing.T) {
	st := testutil.DB(t)
	var courses []model.Course
	for i := range 25 {
		courses = append(courses, model.Course{Game: "smm2", ID: "level" + string(rune('A'+i)), Style: "Super Mario World", Theme: "Airship", Difficulty: "Easy", Name: "Sky"})
	}
	courses = append(courses, model.Course{Game: "smm2", ID: "land", Style: "Super Mario World", Theme: "Ground", Difficulty: "Expert", Name: "Sky"})
	if err := st.UpsertCourses(context.Background(), courses); err != nil {
		t.Fatal(err)
	}
	h := newServer(t, st, nil, nil, "")
	path := "/browse?game=smm2&q=sky&style=Super+Mario+World&theme=Airship&difficulty=Easy"
	code, body, _ := get(h, path)
	body = html.UnescapeString(body)
	for _, want := range []string{"25 courses", `value="Airship" selected`, `value="Easy" selected`, `difficulty=Easy&game=smm2&page=2&q=sky&style=Super+Mario+World&theme=Airship`} {
		if code != 200 || !strings.Contains(body, want) {
			t.Errorf("status %d missing %q", code, want)
		}
	}
	for _, param := range []string{"theme=Airship&difficulty=Expert", "game=smm1&style=Super+Mario+World"} {
		if code, body, _ := get(h, "/browse?"+param); code != 200 || !strings.Contains(body, "No courses match these filters") {
			t.Errorf("expected empty result for %q", param)
		}
	}
}

func TestDiscoveryWindows(t *testing.T) {
	st := testutil.DB(t)
	populate(t, st)
	h := newServer(t, st, nil, nil, "")
	for _, key := range []string{"weekly", "trending"} {
		code, body, _ := get(h, "/browse?game=smm2&sort="+key)
		if code != 200 || !strings.Contains(body, `value="`+key+`" selected`) {
			t.Fatalf("sort %s: %d", key, code)
		}
		if key == "trending" && !strings.Contains(body, "No new plays recorded") {
			t.Fatal("missing empty trend explanation")
		}
	}
}

func TestDelayedFeedNotice(t *testing.T) {
	st := testutil.DB(t)
	populate(t, st)
	s, err := web.New(web.Config{Store: st, Log: slog.New(slog.DiscardHandler), SyncStatus: func() []syncer.Status {
		return []syncer.Status{{Game: "smm1", Stale: true}, {Game: "smm2"}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	for path, want := range map[string]bool{"/": true, "/browse?game=smm1": true, "/browse?game=smm2": false, "/course/smm1/0123456789ABCDEF": true, "/history": false} {
		code, body, _ := get(h, path)
		if code != 200 || strings.Contains(body, "are delayed") != want {
			t.Errorf("%s status=%d want warning=%t", path, code, want)
		}
	}
	code, body, headers := get(h, "/healthz")
	if code != 200 || !strings.Contains(body, `"stale":true`) || headers.Get("Cache-Control") != "no-store" {
		t.Fatal(body)
	}
}
