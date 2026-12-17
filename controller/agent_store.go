package controller

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/shirou/gopsutil/disk"
)

const agentLimit = 1 << 20
const agentCapacity = 2 << 30

type agentStore struct {
	dir               string
	key               []byte
	aead              cipher.AEAD
	devices           map[string]bool
	mu                sync.Mutex
	used              int64
	active            map[string]*agentRun
	offline, reserved int64
	warned            bool
}

var agents *agentStore

func agentHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func newAgentStore(dir, secret string, devices []string) (*agentStore, error) {
	key, err := hex.DecodeString(secret)
	if err != nil || len(key) != 32 || !filepath.IsAbs(dir) {
		return nil, errors.New("invalid agent recovery configuration")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &agentStore{dir: dir, key: key, aead: aead, devices: map[string]bool{}, active: map[string]*agentRun{}}
	for _, hash := range devices {
		if len(hash) == 64 {
			s.devices[hash] = true
		}
	}
	if len(s.devices) == 0 {
		return nil, errors.New("empty installation list")
	}
	return s, nil
}
func agentCapabilities() gin.H {
	return gin.H{"version": 1, "canvas_text_version": 1, "canvas_media_version": 1, "available": agents != nil && agents.available(), "max_bytes": agentLimit, "ttl_seconds": 86400}
}
func (s *agentStore) available() bool {
	u, err := disk.Usage(s.dir)
	if err != nil || u.Free < 20<<30 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.used+s.reserved < agentCapacity*9/10
}
func (s *agentStore) mac(data []byte) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte("agent-ticket-v1"))
	h.Write(data)
	return h.Sum(nil)
}
func (s *agentStore) file(r *model.AgentReceipt) string {
	return filepath.Join(s.dir, agentHash([]byte(r.Execution))+".agent")
}
func (s *agentStore) save(r *model.AgentReceipt, result agentResult) (int64, error) {
	b, err := common.Marshal(result)
	if err != nil || len(b) > agentLimit {
		return 0, errors.New("invalid agent result")
	}
	data := s.aead.Seal(nil, nil, b, []byte(r.Execution+"|"+r.Digest))
	n := int64(len(data))
	// Reserve the exact ciphertext length before I/O. fsync must not block
	// unrelated cancellations, subscriber loss, capabilities or admission.
	s.mu.Lock()
	if n+s.used > agentCapacity {
		s.mu.Unlock()
		return 0, errors.New("agent result capacity")
	}
	s.used += n
	s.mu.Unlock()
	written := false
	defer func() {
		if !written {
			s.mu.Lock()
			s.used -= n
			s.mu.Unlock()
		}
	}()
	path := s.file(r)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return 0, err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return 0, err
	}
	written = true
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.warned && s.used >= agentCapacity*7/10 {
		s.warned = true
		common.SysError("Agent result storage above 70%")
	}
	return n, nil
}
func (s *agentStore) load(r *model.AgentReceipt) (agentResult, error) {
	var result agentResult
	b, err := os.ReadFile(s.file(r))
	if err != nil {
		return result, err
	}
	data, err := s.aead.Open(nil, nil, b, []byte(r.Execution+"|"+r.Digest))
	if err != nil {
		return result, err
	}
	return result, common.Unmarshal(data, &result)
}
func (s *agentStore) clean() error {
	now := time.Now().Unix()
	var rows []model.AgentReceipt
	for {
		if err := model.DB.Where("expires_at > 0 AND expires_at <= ?", now).Limit(128).Find(&rows).Error; err != nil {
			return err
		}
		for i := range rows {
			r := &rows[i]
			s.mu.Lock()
			err := os.Remove(s.file(r))
			if err == nil {
				s.used = max(0, s.used-r.Bytes)
			}
			s.mu.Unlock()
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			if err = r.Expire(); err != nil {
				return err
			}
		}
		if len(rows) < 128 {
			break
		}
	}
	s.mu.Lock()
	s.warned = s.used >= agentCapacity*7/10
	s.mu.Unlock()
	return nil
}

// A crash between fsync and the SQL terminal commit can leave an unowned
// ciphertext. At startup no execution has started. Only touch names produced
// by this store, after enumerating all live references successfully.
func (s *agentStore) restore() error {
	// This opt-in directory belongs to one gateway instance. A crash never leases work to a new executor.
	if err := model.DB.Model(&model.AgentReceipt{}).Where("state=?", "running").Updates(map[string]any{"state": "unknown", "billing": "review"}).Error; err != nil {
		return err
	}
	var live []string
	if err := model.DB.Model(&model.AgentReceipt{}).Where("state=? AND expires_at>0", "completed").Pluck("execution", &live).Error; err != nil {
		return err
	}
	keep := make(map[string]bool, len(live))
	for _, v := range live {
		keep[agentHash([]byte(v))+".agent"] = true
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	// Recompute from the directory on every startup scan, including an
	// initialization retry on the same instance.
	s.used = 0
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".agent" {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".agent")
		if b, err := hex.DecodeString(name); err != nil || len(b) != 32 || name != strings.ToLower(name) {
			continue
		}
		if !keep[e.Name()] {
			if err := os.Remove(filepath.Join(s.dir, e.Name())); err != nil {
				return err
			}
			continue
		}
		if info, err := e.Info(); err == nil {
			s.used += info.Size()
		} else {
			return err
		}
	}
	return s.clean()
}
func StartAgentReceipts() {
	if os.Getenv("OOPII_AGENT_STORE") == "" {
		return
	}
	s, err := newAgentStore(os.Getenv("OOPII_AGENT_STORE"), os.Getenv("OOPII_AGENT_STORE_KEY"), strings.Split(os.Getenv("OOPII_AGENT_DEVICE_HASHES"), ","))
	if err != nil || s.restore() != nil {
		common.SysError("Agent receipts unavailable")
		return
	}
	agents = s
	go func() {
		for range time.Tick(5 * time.Minute) {
			if s.clean() != nil {
				common.SysError("Agent receipt cleanup failed")
			}
		}
	}()
}
