package service

import (
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const RegistrationRiskKey = "RegistrationRiskRules"
const RegistrationAlertAction = "registration.burst"

type RegistrationRules struct {
	SameSource      int `json:"same_source"`
	MultipleSources int `json:"multiple_sources"`
	Hourly          int `json:"hourly_volume"`
	Cooldown        int `json:"cooldown_minutes"`
}

func (r RegistrationRules) Valid() bool {
	for _, threshold := range []int{r.SameSource, r.MultipleSources, r.Hourly} {
		if threshold < 2 || threshold > signupSampleLimit {
			return false
		}
	}
	return r.Cooldown >= 1 && r.Cooldown <= 60
}

func RegistrationRiskRules() RegistrationRules {
	common.OptionMapRWMutex.RLock()
	value := common.OptionMap[RegistrationRiskKey]
	common.OptionMapRWMutex.RUnlock()
	var rules RegistrationRules
	if value == "" || common.UnmarshalJsonStr(value, &rules) != nil || !rules.Valid() {
		return RegistrationRules{SameSource: 3, MultipleSources: 5, Hourly: 5, Cooldown: 10}
	}
	return rules
}

type RegistrationAlert struct {
	Timestamp  int64  `json:"timestamp"`
	UserID     int    `json:"user_id"`
	Rule       string `json:"rule"`
	Threshold  int    `json:"threshold"`
	Recent     int    `json:"recent"`
	Sources    int    `json:"sources"`
	SameSource int    `json:"same_source"`
	SameDomain int    `json:"same_domain"`
	Hour       int    `json:"hour"`
	Capped     bool   `json:"capped"`
}

func recordRegistrationAlert(now time.Time, userID int, rule string, c signupSummary, rules RegistrationRules) {
	limit := rules.Hourly
	switch rule {
	case "same_source":
		limit = rules.SameSource
	case "multiple_sources":
		limit = rules.MultipleSources
	}
	// System actor only. Never attach the signup request, client address or email.
	model.RecordAuditLog(nil, model.AuditLog{
		Username: "system", ActorRole: common.RoleAdminUser, Category: model.AuditCategorySystem,
		Action: RegistrationAlertAction, AuthMethod: "system", Success: true, CreatedAt: now.Unix(),
		Other: model.AuditOther{Op: &model.AuditOperation{Action: RegistrationAlertAction, Params: model.AuditFields{
			"user_id": userID, "rule": rule, "threshold": limit, "recent": c.recent, "sources": c.sources,
			"same_source": c.sameSource, "same_domain": c.sameDomain, "hour": c.hour, "capped": c.hour == signupSampleLimit,
		}}},
	})
}

// The risk page and the administrator inbox read the same durable system events.
func RegistrationAlerts() ([]RegistrationAlert, error) {
	entries, _, err := model.GetAuditLogs(model.AuditLogFilter{Category: model.AuditCategorySystem,
		Action: RegistrationAlertAction, StartTimestamp: time.Now().Add(-7 * 24 * time.Hour).Unix()}, 0, 100, common.RoleRootUser)
	if err != nil {
		return nil, err
	}
	alerts := make([]RegistrationAlert, 0, len(entries))
	for _, entry := range entries {
		if entry.Other.Op == nil {
			continue
		}
		raw, err := common.Marshal(entry.Other.Op.Params)
		if err != nil {
			return nil, err
		}
		var alert RegistrationAlert
		if err = common.Unmarshal(raw, &alert); err != nil {
			return nil, err
		}
		alert.Timestamp = entry.CreatedAt * 1000
		alerts = append(alerts, alert)
	}
	return alerts, nil
}
