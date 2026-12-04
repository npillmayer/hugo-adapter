package plan

import (
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/project"
)

func matchesDesired(doc *project.Document, previous *Plan, env []string, p Plan) bool {
	base, err := baseDocument(doc, previous)
	if err != nil {
		return false
	}
	desired, err := base.Resolve(env)
	return err == nil && desired.Request.ConfigRevision == p.Basis.Desired && same(desired.Context, p.Basis.Context)
}

// MatchesDesired compares current settings/environment with retained intent.
// It performs no Hugo calls and makes no claim about external input freshness.
func (s Service) MatchesDesired(settings string, env []string, id contract.PlanID) (bool, error) {
	doc, store, err := openSettings(settings, env, false)
	if err != nil {
		return false, err
	}
	defer store.Close()
	previous, _, err := active(store)
	if err != nil {
		return false, err
	}
	p, err := load(store, id)
	if err != nil {
		return false, err
	}
	return matchesDesired(doc, previous, env, p), nil
}
