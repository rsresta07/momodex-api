package auth

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"momodex-api/internal/core"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const googleCertsURL = "https://www.googleapis.com/oauth2/v3/certs"

func googleClientID() string { return strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")) }

// googleClaims is the part of a Google ID token we use.
type googleClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	jwt.RegisteredClaims
}

// googleKeys caches Google's signing keys for as long as Google says they are fresh.
type googleKeys struct {
	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	expires time.Time
	fetched time.Time
	fetch   func() (map[string]*rsa.PublicKey, time.Duration, error)
}

var signingKeys = &googleKeys{fetch: fetchGoogleKeys}

// minKeyRefetch stops tokens with made-up key ids from making us hammer Google.
const minKeyRefetch = time.Minute

func (g *googleKeys) get(kid string) (*rsa.PublicKey, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	k, ok := g.keys[kid]
	if ok && now.Before(g.expires) {
		return k, nil
	}
	if now.Sub(g.fetched) >= minKeyRefetch || now.After(g.expires) {
		keys, ttl, err := g.fetch()
		if err != nil {
			return nil, fmt.Errorf("could not load Google's keys: %w", err)
		}
		g.keys, g.fetched, g.expires = keys, now, now.Add(ttl)
	}
	if k, ok := g.keys[kid]; ok {
		return k, nil
	}
	return nil, errors.New("unknown signing key")
}

var maxAgePattern = regexp.MustCompile(`max-age=(\d+)`)

func fetchGoogleKeys() (map[string]*rsa.PublicKey, time.Duration, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	res, err := client.Get(googleCertsURL)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("status %d", res.StatusCode)
	}
	var doc struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return nil, 0, err
	}
	out := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		n, errN := base64.RawURLEncoding.DecodeString(k.N)
		e, errE := base64.RawURLEncoding.DecodeString(k.E)
		if k.Kty != "RSA" || errN != nil || errE != nil {
			continue
		}
		out[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(out) == 0 {
		return nil, 0, errors.New("no usable keys")
	}
	ttl := time.Hour
	if m := maxAgePattern.FindStringSubmatch(res.Header.Get("Cache-Control")); m != nil {
		if s, err := strconv.Atoi(m[1]); err == nil && s > 0 {
			ttl = time.Duration(s) * time.Second
		}
	}
	return out, ttl, nil
}

// verifyGoogleToken checks signature, audience, issuer, expiry and that Google verified the email.
func verifyGoogleToken(raw, clientID string, keys *googleKeys) (*googleClaims, error) {
	claims := &googleClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		return keys.get(kid)
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithAudience(clientID),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil {
		return nil, err
	}
	if claims.Issuer != "accounts.google.com" && claims.Issuer != "https://accounts.google.com" {
		return nil, errors.New("wrong issuer")
	}
	if claims.Subject == "" || claims.Email == "" || !claims.EmailVerified {
		return nil, errors.New("this Google account has no verified email")
	}
	return claims, nil
}

var errEmailLinked = errors.New("this email already belongs to an account linked to a different Google login")

// roleFor makes the ADMIN_EMAIL account the admin and everyone else a user.
func roleFor(email string) string {
	admin := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	if admin != "" && email == admin {
		return "admin"
	}
	return "user"
}

// upsertGoogleUser finds or creates the account and applies the role at every sign-in.
func upsertGoogleUser(db *gorm.DB, g *googleClaims) (*core.User, error) {
	email := strings.ToLower(strings.TrimSpace(g.Email))
	name := strings.TrimSpace(g.Name)
	if name == "" {
		name = "Momo Enthusiast"
	}
	role := roleFor(email)

	var user core.User
	// Google's subject id is permanent, an email is not, so only the id identifies an account.
	err := db.Where("google_id = ?", g.Subject).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user = core.User{Username: name, Email: email, Role: role, AvatarURL: g.Picture, GoogleID: g.Subject}
		res := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&user)
		if res.Error == nil && res.RowsAffected == 0 {
			return nil, errEmailLinked
		}
		return &user, res.Error
	}
	if err != nil {
		return nil, err
	}
	user.Username, user.AvatarURL, user.Role = name, g.Picture, role
	return &user, db.Model(&user).Select("Username", "AvatarURL", "Role").Updates(&user).Error
}

// RegisterAuthRoutes adds sign-in. Google is the only way in; the first sign-in creates the account.
func RegisterAuthRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	authGroup := rg.Group("/auth")

	// Gives the sign-in button the public client id, so it is configured in one place.
	authGroup.GET("/config", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"google_client_id": googleClientID()}})
	})

	authGroup.POST("/google", func(c *gin.Context) {
		clientID := googleClientID()
		if clientID == "" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Google sign-in is not set up on this server yet (GOOGLE_CLIENT_ID is missing)."})
			return
		}
		var req struct {
			Credential string `json:"credential" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Missing Google credential"})
			return
		}
		claims, err := verifyGoogleToken(req.Credential, clientID, signingKeys)
		if err != nil {
			log.Printf("google sign-in rejected: %v", err)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Google sign-in could not be verified. Please try again."})
			return
		}
		user, err := upsertGoogleUser(db, claims)
		if errors.Is(err, errEmailLinked) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		if err == nil {
			err = startSession(c, user.ID)
		}
		if err != nil {
			log.Printf("google sign-in failed: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not sign you in. Please try again."})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": user})
	})

	authGroup.POST("/logout", func(c *gin.Context) {
		setSessionCookie(c, "", -1)
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "logged out"}})
	})

	authGroup.GET("/me", AuthMiddleware(db), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": CurrentUser(c)})
	})
}
