package notify

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"momodex-api/internal/auth"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	maxTokenLength = 4096
	pageSize       = 20
)

// StartFromEnv connects to Firebase and starts sending. It answers nil, which means off, when the
// FIREBASE_* settings are missing or wrong; that never stops the API.
func StartFromEnv(ctx context.Context, db *gorm.DB) *Service {
	cfg, ok, err := ConfigFromEnv()
	if err == nil && !ok {
		log.Println("Notifications are off: no FIREBASE_* settings")
		return nil
	}
	var sender Pusher
	if err == nil {
		sender, err = NewSender(ctx, cfg)
	}
	if err != nil {
		log.Printf("Notifications are off: %v", err)
		return nil
	}
	conn, err := db.DB()
	if err != nil {
		log.Printf("Notifications are off: %v", err)
		return nil
	}
	repo := NewRepository(conn)
	s := NewService(repo, sender, repo.Rules()...)
	s.web = cfg.Web
	s.Start(ctx)
	log.Println("Notifications are on")
	return s
}

// perMinute limits how often one person may call a route.
func perMinute(limit int) gin.HandlerFunc {
	var mu sync.Mutex
	used, window := map[string]int{}, time.Now()
	return func(c *gin.Context) {
		mu.Lock()
		if time.Since(window) > time.Minute {
			used, window = map[string]int{}, time.Now()
		}
		id := auth.CurrentUser(c).ID
		used[id]++
		over := used[id] > limit
		mu.Unlock()
		if over {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "Too many tries. Wait a minute."})
		}
	}
}

type handler struct{ s *Service }

// RegisterRoutes mounts the routes on a group that already requires a session. Everything acts on the
// signed-in person only. Without a service only push/config answers, so the site can hide the rest.
func RegisterRoutes(g *gin.RouterGroup, s *Service) {
	h := handler{s}
	g.GET("/push/config", func(c *gin.Context) {
		var web WebConfig
		if s != nil {
			web = s.web
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"enabled": s != nil, "config": web}})
	})
	on := g.Group("", func(c *gin.Context) {
		if s == nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "Notifications are not set up on the server."})
		}
	})
	on.POST("/push/subscribe", perMinute(30), h.subscribe)
	on.POST("/push/unsubscribe", perMinute(30), h.unsubscribe)
	on.POST("/push/test", perMinute(5), h.test)
	on.GET("", h.list)
	on.GET("/unread-count", h.unread)
	on.POST("/read-all", h.read)
	on.POST("/:id/read", h.read)
	on.GET("/preferences", h.prefs)
	on.PUT("/preferences", h.setPref)
}

func fail(c *gin.Context, err error) {
	log.Printf("notify: %s: %v", c.Request.URL.Path, err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "Something went wrong. Please try again."})
}

func bad(c *gin.Context, text string) { c.JSON(http.StatusBadRequest, gin.H{"error": text}) }

func readDevice(c *gin.Context) (token, kind string, ok bool) {
	var d struct {
		Token      string `json:"token"`
		DeviceType string `json:"device_type"`
	}
	err := c.ShouldBindJSON(&d)
	token, kind = strings.TrimSpace(d.Token), strings.TrimSpace(d.DeviceType)
	if kind == "" {
		kind = "web"
	}
	return token, kind, err == nil && token != "" && len(token) <= maxTokenLength && len(kind) <= 40
}

func (h handler) subscribe(c *gin.Context) {
	token, kind, ok := readDevice(c)
	if !ok {
		bad(c, "Invalid device")
		return
	}
	agent := c.Request.UserAgent()
	agent = strings.ToValidUTF8(agent[:min(300, len(agent))], "")
	if err := h.s.Repo.SaveToken(c.Request.Context(), auth.CurrentUser(c).ID, token, kind, agent); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "on"}})
}

func (h handler) unsubscribe(c *gin.Context) {
	token, _, ok := readDevice(c)
	if !ok {
		bad(c, "Invalid device")
		return
	}
	if err := h.s.Repo.DeleteToken(c.Request.Context(), auth.CurrentUser(c).ID, token); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "off"}})
}

func (h handler) test(c *gin.Context) {
	sent, err := h.s.SendNow(c.Request.Context(), auth.CurrentUser(c).ID, Message{
		Title: "Notifications work", Body: "This is a test from Momodex.", URL: "/notifications", Tag: "test"})
	switch {
	case err != nil:
		log.Printf("notify: test: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Firebase did not accept the message. The server log says why."})
	case sent == 0:
		c.JSON(http.StatusConflict, gin.H{"error": "None of your devices has notifications turned on."})
	default:
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"sent": sent}})
	}
}

func (h handler) list(c *gin.Context) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 100000 {
		bad(c, "page must be 1 or more")
		return
	}
	items, total, err := h.s.Repo.Inbox(c.Request.Context(), auth.CurrentUser(c).ID, pageSize, (page-1)*pageSize)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"items": items, "has_more": page*pageSize < total}})
}

func (h handler) unread(c *gin.Context) {
	n, err := h.s.Repo.Unread(c.Request.Context(), auth.CurrentUser(c).ID)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"count": n}})
}

// read marks one notification read, or all when the path has no id.
func (h handler) read(c *gin.Context) {
	if err := h.s.Repo.MarkRead(c.Request.Context(), auth.CurrentUser(c).ID, c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "read"}})
}

// prefs lists every kind this person can get; kinds never touched are on.
func (h handler) prefs(c *gin.Context) {
	user := auth.CurrentUser(c)
	saved, err := h.s.Repo.Prefs(c.Request.Context(), user.ID)
	if err != nil {
		fail(c, err)
		return
	}
	out := []Pref{}
	for _, kind := range kindsFor(user.Role) {
		i := slices.IndexFunc(saved, func(p Pref) bool { return p.Category == kind })
		out = append(out, Pref{Category: kind, PushEnabled: i < 0 || saved[i].PushEnabled})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

func (h handler) setPref(c *gin.Context) {
	var req struct {
		Category    string `json:"category"`
		PushEnabled *bool  `json:"push_enabled"`
	}
	user := auth.CurrentUser(c)
	if err := c.ShouldBindJSON(&req); err != nil || req.PushEnabled == nil || !slices.Contains(kindsFor(user.Role), req.Category) {
		bad(c, "Invalid preference")
		return
	}
	if err := h.s.Repo.SetPref(c.Request.Context(), user.ID, Pref{Category: req.Category, PushEnabled: *req.PushEnabled}); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "saved"}})
}
