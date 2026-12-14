package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/openpak/mario-maker/internal/auth"
	"github.com/openpak/mario-maker/internal/link"
	"github.com/openpak/mario-maker/internal/model"
	"github.com/openpak/mario-maker/internal/testutil"
	"github.com/openpak/mario-maker/internal/web"
)

func TestPrivateLibrary(t *testing.T) {
	ctx := context.Background()
	st := testutil.DB(t)
	populate(t, st)
	if err := st.UpsertMakers(ctx, []model.Maker{{Game: "smm1", ID: "42", Name: "Maker"}}); err != nil {
		t.Fatal(err)
	}
	links := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("account_id") == "a1" {
			w.Write([]byte(`{"pid":42}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer links.Close()
	au := auth.New(auth.Config{PublicURL: "https://maker.test", InternalURL: "http://unused.test", Secret: "s", SessionKey: strings.Repeat("x", 32)})
	a := au.SessionCookie(auth.User{ID: "a1", DisplayName: "A"}).String()
	b := au.SessionCookie(auth.User{ID: "b2", DisplayName: "B"}).String()
	srv, err := web.New(web.Config{Store: st, Auth: au, Link: link.New(links.URL, "key"), SessionCookie: auth.CookieName})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	const course = "/course/smm2/ABC-DEF-GH1"
	if code, _, _ := get(h, "/library"); code != 303 {
		t.Fatalf("guest %d", code)
	}
	_, page, _ := get(h, course, "Cookie", a)
	match := regexp.MustCompile(`name="csrf" value="([0-9a-f]+)"`).FindStringSubmatch(page)
	if match == nil || !strings.Contains(page, "Add to favourites") {
		t.Fatal("missing favourite control")
	}
	post := func(cookie, id, action string, want int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/favourite/smm2/"+id, strings.NewReader(url.Values{"csrf": {match[1]}, "action": {action}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", action, id, w.Code, want)
		}
	}
	post(b, "ABC-DEF-GH1", "add", 403)
	post(a, "NOPE", "add", 404)
	post(a, "ABC-DEF-GH1", "add", 303)
	post(a, "ABC-DEF-GH1", "add", 303)
	check := func(cookie string, want bool) {
		t.Helper()
		code, body, hdr := get(h, "/library?account_id=a1", "Cookie", cookie)
		if code != 200 || hdr.Get("Cache-Control") != "private, no-store" || strings.Contains(body, course) != want || strings.Contains(body, "/maker/smm1/42") != (cookie == a) {
			t.Fatalf("library isolation %d want=%v", code, want)
		}
	}
	check(a, true)
	check(b, false)
	post(a, "ABC-DEF-GH1", "remove", 303)
	check(a, false)
	post(a, "ABC-DEF-GH1", "add", 303)
	if _, err := st.EraseAccount(ctx, "a1", nil); err != nil {
		t.Fatal(err)
	}
	check(a, false)
	post(a, "ABC-DEF-GH1", "add", 303)
	if err := st.SoftDelete(ctx, "smm2", "ABC-DEF-GH1"); err != nil {
		t.Fatal(err)
	}
	check(a, false)
	post(a, "ABC-DEF-GH1", "add", 404)
}
