package service

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const MidjourneyRoutingKey = "MidjourneyRouting"

// Ordered allowlists are intersected with group, model and current retry constraints.
// Omitted v9_hd inherits v9. An empty list explicitly suspends that route.
type MidjourneyRoutes map[string][]int

func ParseMidjourneyRoutes(raw string) (MidjourneyRoutes, error) {
	var routes MidjourneyRoutes
	invalid := errors.New("invalid Midjourney routing policy")
	if len(raw) > 8192 || common.UnmarshalJsonStr(raw, &routes) != nil || routes["v9"] == nil || routes["hd"] == nil || routes["default"] == nil {
		return nil, invalid
	}
	for route, ids := range routes {
		if (route != "v9" && route != "hd" && route != "default" && route != "v9_hd") || ids == nil {
			return nil, invalid
		}
		seen := make(map[int]bool)
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return nil, invalid
			}
			seen[id] = true
		}
	}
	return routes, nil
}

func SetMidjourneyPromptRoute(c *gin.Context, prompt string) {
	fields := strings.Fields(strings.ToLower(prompt))
	hd, v9 := false, false
	for i, f := range fields {
		switch f {
		case "--hd":
			hd = true
		case "--version", "--v":
			if i+1 < len(fields) && (fields[i+1] == "9" || fields[i+1] == "9.0") {
				v9 = true
			}
		}
	}
	c.Set("mj_hd", hd)
	c.Set("mj_v9", v9)
}

func midjourneyOrder(c *gin.Context, modelName string) ([]int, error) {
	if !c.GetBool("mj_independent") || (modelName != "mj_imagine" && modelName != "mj_fast_imagine" && modelName != "mj_relax_imagine") {
		return nil, nil
	}
	common.OptionMapRWMutex.RLock()
	raw, configured := common.OptionMap[MidjourneyRoutingKey]
	common.OptionMapRWMutex.RUnlock()
	if !configured {
		return nil, nil
	}
	routes, err := ParseMidjourneyRoutes(raw)
	if err != nil {
		return nil, err
	}
	if c.GetBool("mj_v9") {
		if c.GetBool("mj_hd") && routes["v9_hd"] != nil {
			return routes["v9_hd"], nil
		}
		return routes["v9"], nil
	}
	if c.GetBool("mj_hd") {
		return routes["hd"], nil
	}
	return routes["default"], nil
}

func firstMidjourneyChannel(order []int, channels []*model.Channel) *model.Channel {
	for _, id := range order {
		for _, ch := range channels {
			if ch.Id == id && (ch.Type == constant.ChannelTypeMidjourney || ch.Type == constant.ChannelTypeMidjourneyPlus) {
				return ch
			}
		}
	}
	return nil
}
