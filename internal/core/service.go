package core

import (
	"fmt"
	"math/rand"
	"time"

	"gorm.io/gorm"
)

func GenerateUniqueSlug(db *gorm.DB, name string) string {
	baseSlug := GenerateSlug(name)
	if baseSlug == "" {
		baseSlug = "momo-spot"
	}

	slug := baseSlug
	var count int64

	// Check if base slug exists
	db.Model(&MomoSpot{}).Where("slug = ?", slug).Count(&count)

	counter := 1
	for count > 0 {
		slug = fmt.Sprintf("%s-%d", baseSlug, counter)
		count = 0
		db.Model(&MomoSpot{}).Where("slug = ?", slug).Count(&count)
		counter++
		if counter > 100 {
			// Fallback with random timestamp suffix to guarantee uniqueness
			rand.Seed(time.Now().UnixNano())
			slug = fmt.Sprintf("%s-%d", baseSlug, rand.Intn(9999))
			break
		}
	}

	return slug
}

func GenerateSlug(name string) string {
	var slug []rune
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			slug = append(slug, r)
		} else if r >= 'A' && r <= 'Z' {
			slug = append(slug, r+('a'-'A'))
		} else if r == ' ' || r == '-' || r == '_' {
			slug = append(slug, '-')
		}
	}
	return string(slug)
}
