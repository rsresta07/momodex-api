package core

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrSpotNotFound = errors.New("Momo spot not found")
	ErrRatedToday   = errors.New("You already rated this spot today. You can rate it again tomorrow.")
)

// Nepal is always UTC+5:45, so this needs no time zone files on the server.
var nepal = time.FixedZone("NPT", 5*3600+45*60)

// Today is the current date in Nepal, at midnight UTC like a DATE column.
func Today() time.Time {
	n := time.Now().In(nepal)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// startOfToday is the moment the current day began in Nepal.
func startOfToday() time.Time {
	n := time.Now().In(nepal)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, nepal)
}

// lockSpot makes writes to one spot wait for each other, so its stored scores stay right.
func lockSpot(tx *gorm.DB, id string) error {
	var spot MomoSpot
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", id).First(&spot).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSpotNotFound
	}
	return err
}

// CreateSpot saves a spot together with its first review.
func CreateSpot(db *gorm.DB, spot *MomoSpot, first *Review) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Reviews").Create(spot).Error; err != nil {
			return err
		}
		first.SpotID = spot.ID
		if err := AddReview(tx, first); err != nil {
			return err
		}
		return tx.Where("id = ?", spot.ID).First(spot).Error
	})
}

// AddReview logs a visit of the critic. The visit with the latest date sets the official scores.
func AddReview(db *gorm.DB, review *Review) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockSpot(tx, review.SpotID); err != nil {
			return err
		}
		if err := tx.Create(review).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE momo_spots s SET official_score = r.score, official_achar = r.achar,
			official_size = r.size, official_value = r.value, official_notes = r.notes, updated_at = now()
			FROM (SELECT * FROM reviews WHERE spot_id = @id ORDER BY visited_on DESC, created_at DESC LIMIT 1) r
			WHERE s.id = @id`, map[string]interface{}{"id": review.SpotID}).Error
	})
}

// AddRating saves a visitor's rating. Their earlier rating of the spot is kept but stops counting.
// One rating per person, spot and day.
func AddRating(db *gorm.DB, rating *Rating) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockSpot(tx, rating.SpotID); err != nil {
			return err
		}
		mine := tx.Model(&Rating{}).Where("spot_id = ? AND user_id = ?", rating.SpotID, rating.UserID).Session(&gorm.Session{})
		var today int64
		if err := mine.Where("created_at >= ?", startOfToday()).Count(&today).Error; err != nil {
			return err
		}
		if today > 0 {
			return ErrRatedToday
		}
		if err := mine.Where("replaced_at IS NULL").Update("replaced_at", time.Now()).Error; err != nil {
			return err
		}
		if err := tx.Create(rating).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE momo_spots s SET audience_score = r.score, total_audience_count = r.people, updated_at = now()
			FROM (SELECT COALESCE(round(avg(score), 1), 0) AS score, count(*) AS people
				FROM ratings WHERE spot_id = @id AND replaced_at IS NULL) r
			WHERE s.id = @id`, map[string]interface{}{"id": rating.SpotID}).Error
	})
}
