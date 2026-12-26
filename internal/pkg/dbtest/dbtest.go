// Package dbtest gives each test its own empty database schema.
package dbtest

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"momodex-api/internal/pkg/db"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// New makes a temporary schema in TEST_DATABASE_URL, migrates it, and drops it after the test.
// Existing tables are not touched. Without TEST_DATABASE_URL the test is skipped.
func New(t *testing.T) *gorm.DB {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	outer, err := db.Connect(raw)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := outer.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	inner, err := db.Connect(u.String())
	t.Cleanup(func() {
		if inner != nil {
			if c, err := inner.DB(); err == nil {
				c.Close()
			}
		}
		if err := outer.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
		if c, err := outer.DB(); err == nil {
			c.Close()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateUp(inner); err != nil {
		t.Fatal(err)
	}
	return inner
}
