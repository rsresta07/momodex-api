package auth

import (
	"errors"
	"net/http"
	"os"
	"time"

	"momodex-api/internal/core"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

const (
	sessionLength = 30 * 24 * time.Hour
	// Browsers share cookies between ports of one host, so the name must differ from other local apps.
	sessionCookie = "momodex_session"
	userKey       = "current_user"
)

// jwtSecret is read when needed, after main has loaded .env. The server refuses to start without it.
func jwtSecret() []byte {
	return []byte(os.Getenv("JWT_SECRET"))
}

func setSessionCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		// Hosts such as Render end TLS at their proxy and say so in this header.
		Secure: c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https",
	})
}

// startSession signs our own token for the user and sets it as an HttpOnly cookie.
func startSession(c *gin.Context, userID string) error {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(sessionLength).Unix(),
	})
	signed, err := token.SignedString(jwtSecret())
	if err != nil {
		return err
	}
	setSessionCookie(c, signed, int(sessionLength.Seconds()))
	return nil
}

func sessionUserID(raw string) (string, error) {
	secret := jwtSecret()
	if len(secret) == 0 {
		return "", errors.New("JWT_SECRET is not set")
	}
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (interface{}, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", err
	}
	id, _ := claims["user_id"].(string)
	if id == "" {
		return "", errors.New("session without a user")
	}
	return id, nil
}

// AuthMiddleware requires a valid session and loads its user, so name and role are always current.
func AuthMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := c.Cookie(sessionCookie)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Please sign in first"})
			return
		}
		userID, err := sessionUserID(raw)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Your session has ended. Please sign in again."})
			return
		}
		var user core.User
		err = db.Where("id = ?", userID).First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Account not found. Please sign in again."})
			return
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Could not load your account"})
			return
		}
		c.Set(userKey, &user)
		c.Next()
	}
}

// AdminRequired must come after AuthMiddleware.
func AdminRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		if user := CurrentUser(c); user == nil || user.Role != "admin" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Admin access required"})
			return
		}
		c.Next()
	}
}

// CurrentUser is the signed-in user, or nil on a route without AuthMiddleware.
func CurrentUser(c *gin.Context) *core.User {
	v, _ := c.Get(userKey)
	user, _ := v.(*core.User)
	return user
}
