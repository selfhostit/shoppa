package migrations

import (
	"slices"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// guestReadLimits cover what a guest's phone asks as they look and type: the
// list every 20 seconds, the catalogue once, and a product search a moment
// after each word. Barcode lookups can reach Open Food Facts, so they count
// here too.
var guestReadLimits = []core.RateLimitRule{
	{Label: "GET /api/app/shared/", MaxRequests: 120, Duration: 60},
	{Label: "PATCH /api/app/shared/", MaxRequests: 60, Duration: 60},
}

// Guests search, scan and change what they added: rate limits on those
// routes, as on the others a guest uses.
func init() {
	m.Register(func(app core.App) error {
		settings := app.Settings()
		for _, rule := range guestReadLimits {
			if !slices.ContainsFunc(settings.RateLimits.Rules, func(r core.RateLimitRule) bool {
				return r.Label == rule.Label
			}) {
				settings.RateLimits.Rules = append(settings.RateLimits.Rules, rule)
			}
		}
		return app.Save(settings)
	}, func(app core.App) error {
		settings := app.Settings()
		settings.RateLimits.Rules = slices.DeleteFunc(settings.RateLimits.Rules, func(r core.RateLimitRule) bool {
			return slices.ContainsFunc(guestReadLimits, func(g core.RateLimitRule) bool { return g.Label == r.Label })
		})
		return app.Save(settings)
	})
}
