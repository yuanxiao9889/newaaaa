package model

import (
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// AgentReceipt stores a permanent dispatch tombstone. Ciphertext is never
// part of the database, its replicas, binary logs or database backups.
type AgentReceipt struct {
	ID         int64  `gorm:"primaryKey"`
	UserID     int    `gorm:"uniqueIndex:idx_agent_step,priority:1;not null"`
	RequestKey string `gorm:"type:varchar(80);uniqueIndex:idx_agent_step,priority:2;not null"`
	TokenID    int
	Device     string `gorm:"type:varchar(64)"`
	Digest     string `gorm:"type:varchar(64)"`
	Execution  string `gorm:"type:varchar(96);uniqueIndex"`
	State      string `gorm:"type:varchar(16);index"`
	Billing    string `gorm:"type:varchar(24)"`
	Quota      int
	CreatedAt  int64
	FinishedAt int64
	ExpiresAt  int64 `gorm:"index"`
	Bytes      int64
}

func AgentLookup(uid int, key string) (*AgentReceipt, error) {
	var r AgentReceipt
	err := DB.Where("user_id=? AND request_key=?", uid, key).First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &r, err
}
func (r *AgentReceipt) Claim() (bool, error) {
	res := DB.Clauses(clause.OnConflict{DoNothing: true}).Create(r)
	if res.Error != nil || res.RowsAffected != 1 {
		return false, res.Error
	}
	// With MySQL CLIENT_FOUND_ROWS an unchanged duplicate can report one
	// affected row. The persistent execution ID must match this dispatcher.
	if DB.Dialector.Name() == "mysql" {
		var count int64
		err := DB.Model(&AgentReceipt{}).Where("user_id=? AND request_key=? AND execution=?", r.UserID, r.RequestKey, r.Execution).Count(&count).Error
		return count == 1, err
	}
	return true, nil
}
func (r *AgentReceipt) Finish(state, billing string, quota int, size int64) error {
	now := time.Now().Unix()
	var ttl any = int64(0)
	if state == "completed" {
		// The client can durably store a terminal SSE event before billing
		// finishes. Never extend a previously acknowledged body's lifetime.
		ttl = gorm.Expr("CASE WHEN expires_at > 0 THEN expires_at ELSE ? END", now+86400)
	}
	return DB.Model(&AgentReceipt{}).Where("id=? AND execution=? AND state=?", r.ID, r.Execution, "running").
		Updates(map[string]any{"state": state, "billing": billing, "quota": quota, "finished_at": now, "expires_at": ttl, "bytes": size}).Error
}
func (r *AgentReceipt) Ack() error {
	return DB.Model(&AgentReceipt{}).Where("id=? AND execution=? AND state IN ? AND (expires_at=0 OR expires_at>?)", r.ID, r.Execution, []string{"running", "completed"}, time.Now().Unix()).
		Update("expires_at", time.Now().Unix()).Error
}
func (r *AgentReceipt) Expire() error {
	return DB.Model(&AgentReceipt{}).Where("id=? AND state=?", r.ID, "completed").
		Updates(map[string]any{"state": "expired", "bytes": 0, "expires_at": 0}).Error
}
