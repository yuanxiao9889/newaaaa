package controller

import (
	"net/http"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

var registrationRulesMu sync.Mutex

func GetRegistrationRisk(c *gin.Context) {
	alerts, err := service.RegistrationAlerts()
	if err != nil {
		common.ApiErrorT(c, "Failed to load audit records")
		return
	}
	common.ApiSuccess(c, gin.H{"rules": service.RegistrationRiskRules(), "alerts": alerts})
}

func SaveRegistrationRisk(c *gin.Context) {
	var change struct {
		Rules    service.RegistrationRules `json:"rules"`
		Previous service.RegistrationRules `json:"previous"`
	}
	if err := common.DecodeJson(c.Request.Body, &change); err != nil || !change.Rules.Valid() || !change.Previous.Valid() {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
		return
	}
	registrationRulesMu.Lock()
	defer registrationRulesMu.Unlock()
	if service.RegistrationRiskRules() != change.Previous {
		common.ApiErrorStatus(c, http.StatusConflict, common.NewMessage("Registration rules changed. Reload before saving."))
		return
	}
	raw, err := common.Marshal(change.Rules)
	if err != nil || model.UpdateOptionsBulk(map[string]string{service.RegistrationRiskKey: string(raw)}) != nil {
		common.ApiErrorT(c, "Failed to update settings")
		return
	}
	logger.LogInfo(c, common.LogText("Registration alert rules updated by administrator %d", c.GetInt("id")))
	common.ApiSuccess(c, change.Rules)
}
