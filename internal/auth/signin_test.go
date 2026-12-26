package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"momodex-api/internal/core"
	"momodex-api/internal/pkg/dbtest"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestGoogleSignIn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("GOOGLE_CLIENT_ID", "me")
	t.Setenv("ADMIN_EMAIL", "Critic@Example.com")
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	old := signingKeys
	defer func() { signingKeys = old }()
	signingKeys = &googleKeys{fetch: func() (map[string]*rsa.PublicKey, time.Duration, error) {
		return map[string]*rsa.PublicKey{"k1": &key.PublicKey}, time.Hour, nil
	}}
	db := dbtest.New(t)
	r := gin.New()
	RegisterAuthRoutes(r.Group(""), db)

	signIn := func(sub, email string) *httptest.ResponseRecorder {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": "https://accounts.google.com", "aud": "me", "sub": sub,
			"email": email, "email_verified": true, "name": "N", "exp": time.Now().Add(time.Hour).Unix()})
		tok.Header["kid"] = "k1"
		raw, _ := tok.SignedString(key)
		req := httptest.NewRequest("POST", "/auth/google", strings.NewReader(`{"credential":"`+raw+`"}`))
		req.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	role := func(email string) string {
		var u core.User
		db.Where("email = ?", email).First(&u)
		return u.Role
	}

	w := signIn("1", "critic@example.com")
	if w.Code != 200 || role("critic@example.com") != "admin" {
		t.Fatalf("ADMIN_EMAIL must become admin: %d %s", w.Code, w.Body)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("unsafe session cookie: %+v", cookies)
	}
	req := httptest.NewRequest("GET", "/auth/me", nil)
	req.AddCookie(cookies[0])
	me := httptest.NewRecorder()
	r.ServeHTTP(me, req)
	if me.Code != 200 || !strings.Contains(me.Body.String(), "critic@example.com") {
		t.Errorf("the session does not work: %d %s", me.Code, me.Body)
	}

	if w := signIn("2", "eater@example.com"); w.Code != 200 || role("eater@example.com") != "user" {
		t.Errorf("everyone else is a user: %d %s", w.Code, role("eater@example.com"))
	}
	if w := signIn("3", "eater@example.com"); w.Code != 409 {
		t.Errorf("another Google account must not take over an email: %d", w.Code)
	}
	t.Setenv("ADMIN_EMAIL", "someone@example.com")
	if signIn("1", "critic@example.com"); role("critic@example.com") != "user" {
		t.Error("ADMIN_EMAIL must apply at every sign-in")
	}
	var n int64
	if db.Model(&core.User{}).Count(&n); n != 2 {
		t.Errorf("signing in again must not add accounts: %d", n)
	}
}
