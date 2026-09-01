package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"

	"momodex-api/internal/core"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GoogleUserInfo struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

func VerifyGoogleToken(credentialToken string) (*GoogleUserInfo, error) {
	// Call Google OAuth tokeninfo / userinfo endpoint
	resp, err := http.Get("https://oauth2.googleapis.com/tokeninfo?id_token=" + credentialToken)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("invalid google token")
	}

	var googleUser struct {
		Sub           string `json:"sub"`
		Email         string `json:"email"`
		EmailVerified string `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&googleUser); err != nil {
		return nil, err
	}

	return &GoogleUserInfo{
		ID:      googleUser.Sub,
		Email:   googleUser.Email,
		Name:    googleUser.Name,
		Picture: googleUser.Picture,
	}, nil
}

func RegisterAuthRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	authGroup := rg.Group("/auth")
	{
		// Google OAuth Login / Register
		authGroup.POST("/google", func(c *gin.Context) {
			var req struct {
				Credential string `json:"credential" binding:"required"`
			}

			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}

			gUser, err := VerifyGoogleToken(req.Credential)
			if err != nil {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Google authentication failed: " + err.Error()})
				return
			}

			var user core.User
			err = db.Where("email = ? OR google_id = ?", gUser.Email, gUser.ID).First(&user).Error
			if err != nil {
				// Create new user
				adminEmail := os.Getenv("ADMIN_EMAIL")
				role := "user"
				if adminEmail != "" && gUser.Email == adminEmail {
					role = "admin"
				}

				user = core.User{
					Username:  gUser.Name,
					Email:     gUser.Email,
					Role:      role,
					AvatarURL: gUser.Picture,
					GoogleID:  gUser.ID,
				}

				if err := db.Create(&user).Error; err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create user"})
					return
				}
			} else {
				// Update avatar/googleID if needed
				db.Model(&user).Updates(map[string]interface{}{
					"avatar_url": gUser.Picture,
					"google_id":  gUser.ID,
				})
			}

			token, err := GenerateToken(&user)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
				return
			}

			c.JSON(http.StatusOK, gin.H{
				"token": token,
				"user":  user,
			})
		})

		// Simple Demo Auth / Dev Quick Login (allows selecting Admin or User role)
		authGroup.POST("/demo-login", func(c *gin.Context) {
			var req struct {
				Email string `json:"email" binding:"required"`
				Name  string `json:"name" binding:"required"`
				Role  string `json:"role"` // 'admin' or 'user'
			}

			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}

			role := "user"
			if req.Role == "admin" {
				role = "admin"
			}

			var user core.User
			err := db.Where("email = ?", req.Email).First(&user).Error
			if err != nil {
				user = core.User{
					Username:  req.Name,
					Email:     req.Email,
					Role:      role,
					AvatarURL: "https://api.dicebear.com/7.x/bottts/svg?seed=" + req.Name,
				}
				if err := db.Create(&user).Error; err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create user"})
					return
				}
			} else {
				if req.Role != "" {
					db.Model(&user).Update("role", role)
					user.Role = role
				}
			}

			token, err := GenerateToken(&user)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
				return
			}

			c.JSON(http.StatusOK, gin.H{
				"token": token,
				"user":  user,
			})
		})

		// Get current user profile
		authGroup.GET("/me", AuthMiddleware(), func(c *gin.Context) {
			user, err := GetCurrentUser(c, db)
			if err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"data": user})
		})
	}
}
