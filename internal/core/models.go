package core

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type MomoSpot struct {
	ID          string    `gorm:"primaryKey;type:uuid" json:"id"`
	Name        string    `gorm:"not null" json:"name"`
	Slug        string    `gorm:"uniqueIndex;not null" json:"slug"`
	Address     string    `gorm:"not null" json:"address"`
	City        string    `gorm:"default:'Kathmandu'" json:"city"`
	Latitude    float64   `gorm:"not null" json:"latitude"`
	Longitude   float64   `gorm:"not null" json:"longitude"`
	PriceRange  string    `gorm:"default:'Rs. 120 - 250'" json:"price_range"`
	ImageURL    string    `json:"image_url"`
	Description string    `json:"description"`
	
	// Creator/Official One-Bite Score (0.0 - 5.0 scale)
	OfficialScore float64 `gorm:"not null;default:0.0" json:"official_score"`
	OfficialAchar float64 `gorm:"not null;default:0.0" json:"official_achar"`
	OfficialSize  float64 `gorm:"not null;default:0.0" json:"official_size"`
	OfficialValue float64 `gorm:"not null;default:0.0" json:"official_value"`
	OfficialNotes string  `json:"official_notes"`

	// Community Audience Rating Aggregates (calculated from comments 0.0 - 5.0)
	AudienceScore      float64 `gorm:"default:0.0" json:"audience_score"`
	TotalAudienceCount int     `gorm:"default:0" json:"total_audience_count"`

	SpecialtyType string `json:"specialty_type"` // e.g. Buff Steam, Jhol Momo
	MomoType      string `json:"momo_type"`      // e.g. Steam, Kothey, C-Momo
	MeatType      string `json:"meat_type"`      // e.g. Buff, Chicken, Pork, Veg

	Comments  []Comment `gorm:"foreignKey:SpotID;constraint:OnDelete:CASCADE;" json:"comments,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *MomoSpot) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.New().String()
	}
	return nil
}

type Comment struct {
	ID          string    `gorm:"primaryKey;type:uuid" json:"id"`
	SpotID      string    `gorm:"type:uuid;not null;index" json:"spot_id"`
	UserName    string    `gorm:"default:'Momo Enthusiast'" json:"user_name"`
	UserScore   float64   `gorm:"not null" json:"user_score"` // 0.0 - 5.0 audience/comment score
	CommentText string    `json:"comment_text"`
	CreatedAt   time.Time `json:"created_at"`
}

func (c *Comment) BeforeCreate(tx *gorm.DB) error {
	if c.ID == "" {
		c.ID = uuid.New().String()
	}
	return nil
}

type User struct {
	ID        string    `gorm:"primaryKey;type:uuid" json:"id"`
	Username  string    `gorm:"not null" json:"username"`
	Email     string    `gorm:"uniqueIndex;not null" json:"email"`
	Role      string    `gorm:"default:'user'" json:"role"` // 'admin' or 'user'
	AvatarURL string    `json:"avatar_url"`
	GoogleID  string    `gorm:"index" json:"google_id,omitempty"`
	Password  string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = uuid.New().String()
	}
	if u.Role == "" {
		u.Role = "user"
	}
	return nil
}
