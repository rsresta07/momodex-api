package routes

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"momodex-api/internal/auth"
	"momodex-api/internal/core"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	// minRankedRatings is how many people must have rated a spot before the audience ranking lists it.
	minRankedRatings = 3
	ratingsPerPage   = 20
)

func badRequest(c *gin.Context, err error) {
	msg := "The request could not be read"
	var fields validator.ValidationErrors
	if errors.As(err, &fields) {
		msg = fields[0].Field() + " is missing or out of range"
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": msg})
}

// fail answers known problems with their own message and hides the details of the rest.
func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, core.ErrSpotNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, core.ErrRatedToday):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Something went wrong. Please try again."})
	}
}

// contains is an ILIKE pattern that treats the text literally.
func contains(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
}

// spotID reads the :id of a write route, which must be a real id.
func spotID(c *gin.Context) (string, error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return "", core.ErrSpotNotFound
	}
	return id.String(), nil
}

// parseVisit reads the day of a visit; empty means today. A visit cannot be in the future.
func parseVisit(raw string) (time.Time, bool) {
	if raw == "" {
		return core.Today(), true
	}
	day, err := time.Parse(time.DateOnly, raw)
	return day, err == nil && !day.After(core.Today())
}

// RegisterSpotRoutes adds spots, reviews and ratings. changed is called after each one is saved.
func RegisterSpotRoutes(rg *gin.RouterGroup, db *gorm.DB, changed func()) {
	signedIn, admin := auth.AuthMiddleware(db), auth.AdminRequired()

	rg.GET("/spots", listSpots(db))
	rg.GET("/spots/:id", getSpot(db))
	rg.POST("/spots", signedIn, admin, createSpot(db, changed))
	rg.POST("/spots/:id/reviews", signedIn, admin, addReview(db, changed))
	rg.GET("/spots/:id/ratings", listRatings(db))
	rg.POST("/spots/:id/ratings", signedIn, addRating(db, changed))

	// The top ten by critic score.
	rg.GET("/leaderboard", func(c *gin.Context) {
		spots := []core.MomoSpot{}
		if err := db.Order("official_score DESC, created_at DESC").Limit(10).Find(&spots).Error; err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": spots})
	})
}

func listSpots(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		query := db.Model(&core.MomoSpot{})
		if city := c.Query("city"); city != "" {
			query = query.Where("city ILIKE ?", contains(city))
		}
		if kind := c.Query("specialty"); kind != "" {
			query = query.Where("specialty_type ILIKE @k OR array_to_string(momo_types || meat_types, ', ') ILIKE @k",
				map[string]interface{}{"k": contains(kind)})
		}
		search := strings.TrimSpace(c.Query("search"))
		if search != "" {
			query = query.Where("name ILIKE @s OR address ILIKE @s", map[string]interface{}{"s": contains(search)})
		}

		switch c.Query("sort") {
		case "audience_desc":
			// A search still finds spots with few ratings, below the ranked ones.
			if search == "" {
				query = query.Where("total_audience_count >= ?", minRankedRatings)
			}
			query = query.Order("(total_audience_count >= " + strconv.Itoa(minRankedRatings) + ") DESC, audience_score DESC, total_audience_count DESC")
		case "newest":
			query = query.Order("created_at DESC")
		default:
			query = query.Order("official_score DESC, created_at DESC")
		}

		spots := []core.MomoSpot{}
		if err := query.Find(&spots).Error; err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": spots})
	}
}

// getSpot finds a spot by id or slug and adds the critic's reviews, newest visit first.
func getSpot(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		column := "slug"
		if _, err := uuid.Parse(c.Param("id")); err == nil {
			column = "id"
		}
		var spot core.MomoSpot
		err := db.Preload("Reviews", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("visited_on DESC, created_at DESC")
		}).Where(column+" = ?", c.Param("id")).First(&spot).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = core.ErrSpotNotFound
		}
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": spot})
	}
}

func createSpot(db *gorm.DB, changed func()) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Name          string   `json:"name" binding:"required,max=200"`
			Address       string   `json:"address" binding:"required,max=500"`
			City          string   `json:"city" binding:"max=100"`
			Latitude      *float64 `json:"latitude" binding:"required,min=-90,max=90"`
			Longitude     *float64 `json:"longitude" binding:"required,min=-180,max=180"`
			PriceRange    string   `json:"price_range" binding:"max=100"`
			Description   string   `json:"description" binding:"max=2000"`
			SpecialtyType string   `json:"specialty_type" binding:"max=200"`
			MomoTypes     []string `json:"momo_types" binding:"max=20"`
			MeatTypes     []string `json:"meat_types" binding:"max=20"`
			OfficialScore *float64 `json:"official_score" binding:"required,min=0,max=5"`
			OfficialAchar float64  `json:"official_achar" binding:"required,min=1,max=5"`
			OfficialSize  float64  `json:"official_size" binding:"required,min=1,max=5"`
			OfficialValue float64  `json:"official_value" binding:"required,min=1,max=5"`
			OfficialNotes string   `json:"official_notes" binding:"max=5000"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			badRequest(c, err)
			return
		}
		if req.City == "" {
			req.City = "Kathmandu"
		}
		if req.MomoTypes == nil {
			req.MomoTypes = []string{}
		}
		if req.MeatTypes == nil {
			req.MeatTypes = []string{}
		}
		spot := core.MomoSpot{
			Name: req.Name, Slug: core.GenerateUniqueSlug(db, req.Name), Address: req.Address, City: req.City,
			Latitude: *req.Latitude, Longitude: *req.Longitude, PriceRange: req.PriceRange, Description: req.Description,
			SpecialtyType: req.SpecialtyType, MomoTypes: req.MomoTypes, MeatTypes: req.MeatTypes,
		}
		first := core.Review{
			Score: *req.OfficialScore, Achar: req.OfficialAchar, Size: req.OfficialSize, Value: req.OfficialValue,
			Notes: req.OfficialNotes, Reason: "First visit", VisitedOn: core.Today(),
		}
		if err := core.CreateSpot(db, &spot, &first); err != nil {
			fail(c, err)
			return
		}
		changed()
		c.JSON(http.StatusCreated, gin.H{"data": spot})
	}
}

func addReview(db *gorm.DB, changed func()) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := spotID(c)
		if err != nil {
			fail(c, err)
			return
		}
		var req struct {
			Score     *float64 `json:"score" binding:"required,min=0,max=5"`
			Achar     float64  `json:"achar" binding:"required,min=1,max=5"`
			Size      float64  `json:"size" binding:"required,min=1,max=5"`
			Value     float64  `json:"value" binding:"required,min=1,max=5"`
			Notes     string   `json:"notes" binding:"max=5000"`
			Reason    string   `json:"reason" binding:"max=200"`
			VisitedOn string   `json:"visited_on"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			badRequest(c, err)
			return
		}
		day, ok := parseVisit(req.VisitedOn)
		if !ok {
			c.JSON(http.StatusBadRequest, gin.H{"error": "The visit date must be a real day, not in the future"})
			return
		}
		review := core.Review{SpotID: id, Score: *req.Score, Achar: req.Achar, Size: req.Size, Value: req.Value,
			Notes: req.Notes, Reason: req.Reason, VisitedOn: day}
		if err := core.AddReview(db, &review); err != nil {
			fail(c, err)
			return
		}
		changed()
		c.JSON(http.StatusCreated, gin.H{"data": review})
	}
}

// listRatings gives one page, newest first, including ratings that no longer count.
func listRatings(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := spotID(c)
		if err != nil {
			fail(c, err)
			return
		}
		page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
		if err != nil || page < 1 || page > 100000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "page must be 1 or more"})
			return
		}
		ratings := []core.Rating{}
		err = db.Select("ratings.*, users.username AS user_name").Joins("JOIN users ON users.id = ratings.user_id").
			Where("ratings.spot_id = ?", id).Order("ratings.created_at DESC, ratings.id").
			Offset((page - 1) * ratingsPerPage).Limit(ratingsPerPage + 1).Find(&ratings).Error
		if err != nil {
			fail(c, err)
			return
		}
		more := len(ratings) > ratingsPerPage
		if more {
			ratings = ratings[:ratingsPerPage]
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"items": ratings, "has_more": more}})
	}
}

func addRating(db *gorm.DB, changed func()) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := spotID(c)
		if err != nil {
			fail(c, err)
			return
		}
		var req struct {
			Score   *float64 `json:"score" binding:"required,min=0,max=5"`
			Comment string   `json:"comment" binding:"required,max=2000"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			badRequest(c, err)
			return
		}
		user := auth.CurrentUser(c)
		rating := core.Rating{SpotID: id, UserID: user.ID, Score: *req.Score, Comment: strings.TrimSpace(req.Comment)}
		if rating.Comment == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Please write a comment"})
			return
		}
		if err := core.AddRating(db, &rating); err != nil {
			fail(c, err)
			return
		}
		changed()
		rating.UserName = user.Username
		c.JSON(http.StatusCreated, gin.H{"data": rating})
	}
}
