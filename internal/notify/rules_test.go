package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"momodex-api/internal/auth"
	"momodex-api/internal/core"
	"momodex-api/internal/pkg/dbtest"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestRulesAndRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "s")
	db := dbtest.New(t)
	conn, _ := db.DB()
	ctx, repo, push := context.Background(), NewRepository(conn), &fakePush{}
	svc := NewService(repo, push, repo.Rules()...)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	person := func(name, role string) core.User {
		u := core.User{Username: name, Email: name, GoogleID: name, Role: role}
		must(db.Create(&u).Error)
		must(repo.SaveToken(ctx, u.ID, name, "web", ""))
		return u
	}
	critic, ann, _ := person("critic", "admin"), person("ann", "user"), person("bob", "user")

	run := func() []string {
		push.sent = nil
		for range 2 { // the second time must add nothing
			svc.RunRules(ctx, time.Now())
			svc.Deliver(ctx)
		}
		slices.Sort(push.sent)
		return push.sent
	}
	expect := func(what string, want ...string) {
		t.Helper()
		if got := run(); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	spot := core.MomoSpot{Name: "Patan Momo", Slug: "patan", Address: "x", City: "Lalitpur", MomoTypes: []string{}, MeatTypes: []string{}}
	must(core.CreateSpot(db, &spot, &core.Review{Score: 4, Achar: 4, Size: 4, Value: 4, VisitedOn: core.Today()}))
	expect("new spot", "ann New momo spot: Patan Momo", "bob New momo spot: Patan Momo")
	person("late", "user")
	expect("joined after the spot")
	must(core.AddRating(db, &core.Rating{SpotID: spot.ID, UserID: ann.ID, Score: 5, Comment: "x"}))
	expect("new rating", "critic New rating for Patan Momo")
	must(core.AddReview(db, &core.Review{SpotID: spot.ID, Score: 1, Achar: 1, Size: 1, Value: 1, VisitedOn: core.Today().AddDate(0, 0, -9)}))
	expect("visit logged late")
	must(core.AddReview(db, &core.Review{SpotID: spot.ID, Score: 3, Achar: 1, Size: 1, Value: 1, VisitedOn: core.Today()}))
	expect("critic went back", "ann New score for Patan Momo")

	r := gin.New()
	RegisterRoutes(r.Group("/n", auth.AuthMiddleware(db)), svc)
	call := func(u core.User, method, path, body string) *httptest.ResponseRecorder {
		tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": u.ID, "exp": time.Now().Add(time.Hour).Unix()}).SignedString([]byte("s"))
		req := httptest.NewRequest(method, "/n"+path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "momodex_session", Value: tok})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	var inbox struct {
		Data struct{ Items []Notification }
	}
	must(json.Unmarshal(call(ann, "GET", "", "").Body.Bytes(), &inbox))
	if len(inbox.Data.Items) != 2 || inbox.Data.Items[0].URL != "/spots/patan" {
		t.Errorf("inbox: %+v", inbox)
	}
	for _, tc := range []struct {
		who                      core.User
		method, path, body, want string
		code                     int
	}{
		{ann, "GET", "/unread-count", "", `"count":2`, 200},
		{critic, "POST", "/" + inbox.Data.Items[0].ID + "/read", "", "", 200}, // not the critic's
		{ann, "GET", "/unread-count", "", `"count":2`, 200},
		{ann, "POST", "/read-all", "", "", 200},
		{ann, "GET", "/unread-count", "", `"count":0`, 200},
		{ann, "PUT", "/preferences", `{"category":"ratings","push_enabled":false}`, "", 400}, // admin only
		{ann, "PUT", "/preferences", `{"category":"spots","push_enabled":false}`, "", 200},
		{ann, "GET", "/preferences", "", `{"category":"spots","push_enabled":false}`, 200},
		{critic, "GET", "/preferences", "", `[{"category":"ratings","push_enabled":true}]`, 200},
		{ann, "POST", "/push/subscribe", `{"token":""}`, "", 400},
		{ann, "POST", "/push/test", "", `"sent":1`, 200},
		{ann, "POST", "/push/unsubscribe", `{"token":"ann"}`, "", 200},
		{ann, "POST", "/push/test", "", "", 409},
	} {
		if w := call(tc.who, tc.method, tc.path, tc.body); w.Code != tc.code || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body)
		}
	}
	for range 5 {
		call(ann, "POST", "/push/test", "")
	}
	if w := call(ann, "POST", "/push/test", ""); w.Code != 429 {
		t.Errorf("rate limit: %d", w.Code)
	}
}
