// Package places looks up addresses for the admin's "Add spot" form.
//
// It uses OpenStreetMap's Nominatim, whose policy binds the whole site: at most one request a second,
// an identifying User-Agent, cached results, and no search while typing.
// https://operations.osmfoundation.org/policies/nominatim/
package places

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	defaultURL   = "https://nominatim.openstreetmap.org/search"
	userAgent    = "Momodex/1.0 (momo rating site; place search)"
	cacheFor     = 24 * time.Hour
	cacheEntries = 500
)

type Place struct {
	Name      string  `json:"name"`
	City      string  `json:"city"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type cached struct {
	places []Place
	until  time.Time
}

type Searcher struct {
	url    string
	gap    time.Duration // least time between two requests
	client *http.Client

	mu    sync.Mutex // also keeps requests one at a time
	last  time.Time
	cache map[string]cached
}

// NewSearcher uses PLACE_SEARCH_URL when set, so the provider can change without a new release.
func NewSearcher() *Searcher {
	u := strings.TrimSpace(os.Getenv("PLACE_SEARCH_URL"))
	if u == "" {
		u = defaultURL
	}
	return &Searcher{url: u, gap: 1100 * time.Millisecond, client: &http.Client{Timeout: 10 * time.Second}, cache: map[string]cached{}}
}

func (s *Searcher) Search(ctx context.Context, text string) ([]Place, error) {
	key := strings.ToLower(strings.Join(strings.Fields(text), " "))
	s.mu.Lock()
	defer s.mu.Unlock()
	if hit, ok := s.cache[key]; ok && time.Now().Before(hit.until) {
		return hit.places, nil
	}
	if wait := s.gap - time.Since(s.last); wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	places, err := s.fetch(ctx, key)
	s.last = time.Now()
	if err != nil {
		return nil, err
	}
	if len(s.cache) >= cacheEntries {
		s.cache = map[string]cached{}
	}
	s.cache[key] = cached{places, time.Now().Add(cacheFor)}
	return places, nil
}

func (s *Searcher) fetch(ctx context.Context, text string) ([]Place, error) {
	u, err := url.Parse(s.url)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	for k, v := range map[string]string{"format": "json", "q": text, "countrycodes": "np", "addressdetails": "1", "limit": "5", "accept-language": "en"} {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("place search answered %d", res.StatusCode)
	}
	var found []struct {
		DisplayName string            `json:"display_name"`
		Lat         string            `json:"lat"`
		Lon         string            `json:"lon"`
		Address     map[string]string `json:"address"`
	}
	if err := json.NewDecoder(res.Body).Decode(&found); err != nil {
		return nil, err
	}
	places := []Place{}
	for _, f := range found {
		lat, errLat := strconv.ParseFloat(f.Lat, 64)
		lon, errLon := strconv.ParseFloat(f.Lon, 64)
		if errLat != nil || errLon != nil {
			continue
		}
		city := ""
		for _, k := range []string{"city", "town", "municipality", "village", "county"} {
			if city = f.Address[k]; city != "" {
				break
			}
		}
		places = append(places, Place{Name: f.DisplayName, City: city, Latitude: lat, Longitude: lon})
	}
	return places, nil
}

// Handler answers GET /places?q=. Put it behind the admin check.
func (s *Searcher) Handler(c *gin.Context) {
	text := strings.TrimSpace(c.Query("q"))
	if n := len([]rune(text)); n < 3 || n > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Type at least 3 letters to search"})
		return
	}
	places, err := s.Search(c.Request.Context(), text)
	if err != nil {
		log.Printf("place search: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Place search is not available right now. You can place the pin by hand."})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": places})
}
