package routes

import (
	"net/http"

	"momodex-api/internal/auth"
	"momodex-api/internal/core"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterSpotRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	spotsGroup := rg.Group("/spots")
	{
		// List Momo Spots
		spotsGroup.GET("", func(c *gin.Context) {
			var spots []core.MomoSpot
			query := db.Model(&core.MomoSpot{})

			if city := c.Query("city"); city != "" {
				query = query.Where("city ILIKE ?", "%"+city+"%")
			}
			if specialty := c.Query("specialty"); specialty != "" {
				query = query.Where("specialty_type ILIKE ? OR momo_type ILIKE ?", "%"+specialty+"%", "%"+specialty+"%")
			}
			if search := c.Query("search"); search != "" {
				query = query.Where("name ILIKE ? OR address ILIKE ?", "%"+search+"%", "%"+search+"%")
			}

			sort := c.DefaultQuery("sort", "rating_desc")
			switch sort {
			case "rating_desc":
				query = query.Order("official_score DESC")
			case "audience_desc":
				query = query.Order("audience_score DESC")
			case "newest":
				query = query.Order("created_at DESC")
			}

			if err := query.Find(&spots).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}

			c.JSON(http.StatusOK, gin.H{"data": spots})
		})

		// Get Single Momo Spot detail with all user comments
		spotsGroup.GET("/:id", func(c *gin.Context) {
			idOrSlug := c.Param("id")
			var spot core.MomoSpot

			if err := db.Preload("Comments", func(tx *gorm.DB) *gorm.DB {
				return tx.Order("created_at DESC")
			}).Where("id = ? OR slug = ?", idOrSlug, idOrSlug).First(&spot).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "Momo spot not found"})
				return
			}

			c.JSON(http.StatusOK, gin.H{"data": spot})
		})

		// Create Spot (Admin Only)
		spotsGroup.POST("", auth.AuthMiddleware(), auth.AdminRequired(), func(c *gin.Context) {
			var req struct {
				Name          string  `json:"name" binding:"required"`
				Address       string  `json:"address" binding:"required"`
				City          string  `json:"city"`
				Latitude      float64 `json:"latitude" binding:"required"`
				Longitude     float64 `json:"longitude" binding:"required"`
				PriceRange    string  `json:"price_range"`
				ImageURL      string  `json:"image_url"`
				Description   string  `json:"description"`
				Specialty     string  `json:"specialty"`
				MomoType      string  `json:"momo_type"`
				MeatType      string  `json:"meat_type"`
				OfficialScore float64 `json:"official_score" binding:"required"` // 0.0 - 5.0
				OfficialAchar float64 `json:"official_achar" binding:"required"` // 1.0 - 5.0
				OfficialSize  float64 `json:"official_size" binding:"required"`  // 1.0 - 5.0
				OfficialValue float64 `json:"official_value" binding:"required"` // 1.0 - 5.0
				OfficialNotes string  `json:"official_notes"`
			}

			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}

			if req.City == "" {
				req.City = "Kathmandu"
			}
			if req.PriceRange == "" {
				req.PriceRange = "Rs. 150 - 300"
			}

			uniqueSlug := core.GenerateUniqueSlug(db, req.Name)

			spot := core.MomoSpot{
				Name:          req.Name,
				Slug:          uniqueSlug,
				Address:       req.Address,
				City:          req.City,
				Latitude:      req.Latitude,
				Longitude:     req.Longitude,
				PriceRange:    req.PriceRange,
				ImageURL:      req.ImageURL,
				Description:   req.Description,
				SpecialtyType: req.Specialty,
				MomoType:      req.MomoType,
				MeatType:      req.MeatType,
				OfficialScore: req.OfficialScore,
				OfficialAchar: req.OfficialAchar,
				OfficialSize:  req.OfficialSize,
				OfficialValue: req.OfficialValue,
				OfficialNotes: req.OfficialNotes,
			}

			if err := db.Create(&spot).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}

			c.JSON(http.StatusCreated, gin.H{"data": spot})
		})
	}

	commentsGroup := rg.Group("/comments")
	{
		// Post a user comment WITH a 0.0 - 5.0 score rating (Any Authenticated User)
		commentsGroup.POST("", auth.AuthMiddleware(), func(c *gin.Context) {
			var req struct {
				SpotID      string  `json:"spot_id" binding:"required"`
				UserName    string  `json:"user_name"`
				UserScore   float64 `json:"user_score" binding:"required"` // 0.0 - 5.0 audience rating
				CommentText string  `json:"comment_text" binding:"required"`
			}

			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}

			username := c.GetString("username")
			if username != "" {
				req.UserName = username
			} else if req.UserName == "" {
				req.UserName = "Momo Enthusiast"
			}

			var spot core.MomoSpot
			if err := db.Where("id = ?", req.SpotID).First(&spot).Error; err != nil {
				c.JSON(http.StatusNotFound, gin.H{"error": "Momo spot not found"})
				return
			}

			comment := core.Comment{
				SpotID:      req.SpotID,
				UserName:    req.UserName,
				UserScore:   req.UserScore,
				CommentText: req.CommentText,
			}

			if err := db.Create(&comment).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}

			// Recalculate Audience Score average for this spot
			var comments []core.Comment
			db.Where("spot_id = ?", req.SpotID).Find(&comments)

			var totalScore float64
			for _, cm := range comments {
				totalScore += cm.UserScore
			}

			avgAudience := totalScore / float64(len(comments))
			avgAudience = float64(int(avgAudience*10)) / 10.0

			db.Model(&spot).Updates(map[string]interface{}{
				"audience_score":       avgAudience,
				"total_audience_count": len(comments),
			})

			c.JSON(http.StatusCreated, gin.H{"data": comment})
		})
	}

	// Leaderboard endpoint based on official score
	rg.GET("/leaderboard", func(c *gin.Context) {
		var topSpots []core.MomoSpot
		if err := db.Order("official_score DESC").Limit(10).Find(&topSpots).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": topSpots})
	})
}
