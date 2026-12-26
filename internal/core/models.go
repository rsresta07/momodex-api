package core

import (
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// The tables are defined in db/migrations; these structs only map to them.

type MomoSpot struct {
	ID            string         `gorm:"primaryKey" json:"id"`
	Name          string         `json:"name"`
	Slug          string         `json:"slug"`
	Address       string         `json:"address"`
	City          string         `json:"city"`
	Latitude      float64        `json:"latitude"`
	Longitude     float64        `json:"longitude"`
	PriceRange    string         `json:"price_range"`
	Description   string         `json:"description"`
	SpecialtyType string         `json:"specialty_type"`                // e.g. Signature Buff Jhol
	MomoTypes     pq.StringArray `gorm:"type:text[]" json:"momo_types"` // e.g. Steam Momo, C-Momo
	MeatTypes     pq.StringArray `gorm:"type:text[]" json:"meat_types"` // e.g. Buff, Veg

	// Copied from the newest review. Change them only through AddReview.
	OfficialScore float64 `json:"official_score"`
	OfficialAchar float64 `json:"official_achar"`
	OfficialSize  float64 `json:"official_size"`
	OfficialValue float64 `json:"official_value"`
	OfficialNotes string  `json:"official_notes"`

	// Counted from ratings that are not replaced. Change them only through AddRating.
	AudienceScore      float64 `json:"audience_score"`
	TotalAudienceCount int     `json:"total_audience_count"`

	Reviews   []Review  `gorm:"foreignKey:SpotID" json:"reviews,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *MomoSpot) BeforeCreate(*gorm.DB) error { return setID(&s.ID) }

// Review is one visit of the critic.
type Review struct {
	ID        string    `gorm:"primaryKey" json:"id"`
	SpotID    string    `json:"spot_id"`
	Score     float64   `json:"score"`
	Achar     float64   `json:"achar"`
	Size      float64   `json:"size"`
	Value     float64   `json:"value"`
	Notes     string    `json:"notes"`
	Reason    string    `json:"reason"`
	VisitedOn time.Time `gorm:"type:date" json:"visited_on"`
	CreatedAt time.Time `json:"created_at"`
}

func (r *Review) BeforeCreate(*gorm.DB) error { return setID(&r.ID) }

// Rating is one visitor's score and comment. It is never edited; a newer one replaces it.
type Rating struct {
	ID         string     `gorm:"primaryKey" json:"id"`
	SpotID     string     `json:"spot_id"`
	UserID     string     `json:"-"`
	UserName   string     `gorm:"->" json:"user_name"` // read from users
	Score      float64    `json:"score"`
	Comment    string     `json:"comment"`
	CreatedAt  time.Time  `json:"created_at"`
	ReplacedAt *time.Time `json:"replaced_at"`
}

func (r *Rating) BeforeCreate(*gorm.DB) error { return setID(&r.ID) }

type User struct {
	ID        string    `gorm:"primaryKey" json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"` // 'admin' or 'user'
	AvatarURL string    `json:"avatar_url"`
	GoogleID  string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

func (u *User) BeforeCreate(*gorm.DB) error { return setID(&u.ID) }

func setID(id *string) error {
	if *id == "" {
		*id = uuid.NewString()
	}
	return nil
}
