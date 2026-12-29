package route

import (
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/common/set"
	"github.com/HoshizukiMio/Minecraft-Server-Proxy/v3/config"

	"github.com/phuslu/log"
)

type CustomRuleInitializer = func(logger *log.Logger, config *config.Rule, listMap map[string]set.StringSet) (Rule, error)

func (r *Router) RegisterCustomRule(name string, initializer CustomRuleInitializer) error {
	if r.ruleRegistry == nil {
		r.ruleRegistry = make(map[string]CustomRuleInitializer)
	}
	if initializer == nil {
		delete(r.ruleRegistry, name)
	} else {
		r.ruleRegistry[name] = initializer
	}
	return nil
}
