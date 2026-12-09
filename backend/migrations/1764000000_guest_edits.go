package migrations

import (
	"slices"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// guestRateLimits keep a guest's link from being used to flood a list: guests
// add, tick and remove through these routes, without an account.
var guestRateLimits = []core.RateLimitRule{
	{Label: "POST /api/app/shared/", MaxRequests: 60, Duration: 60},
	{Label: "DELETE /api/app/shared/", MaxRequests: 30, Duration: 60},
}

// Guests who add and remove: a share can now let its guest put items on the
// list, and take off what they put on themselves. Each item a guest adds
// keeps the name they gave and the share it came through, so the household
// sees "Oma" next to it. A share runs out on its expiry date; shares made
// before this have none and keep working until they are stopped.
func init() {
	m.Register(func(app core.App) error {
		shares, err := app.FindCollectionByNameOrId("shares")
		if err != nil {
			return err
		}
		shares.Fields.Add(
			// set by the server: can_edit also lets the guest tick off
			&core.BoolField{Name: "can_edit"},
			// set by the server when not sent; empty is never
			&core.DateField{Name: "expires"},
		)
		if err := app.Save(shares); err != nil {
			return err
		}

		items, err := app.FindCollectionByNameOrId("items")
		if err != nil {
			return err
		}
		items.Fields.Add(
			// the name a guest gave; set by the server
			&core.TextField{Name: "guest", Max: 30},
			// the share a guest added it through; emptied when the share goes
			&core.RelationField{Name: "share", CollectionId: shares.Id, MaxSelect: 1},
		)
		if err := app.Save(items); err != nil {
			return err
		}

		settings := app.Settings()
		for _, rule := range guestRateLimits {
			if !slices.ContainsFunc(settings.RateLimits.Rules, func(r core.RateLimitRule) bool {
				return r.Label == rule.Label
			}) {
				settings.RateLimits.Rules = append(settings.RateLimits.Rules, rule)
			}
		}
		return app.Save(settings)
	}, func(app core.App) error {
		items, err := app.FindCollectionByNameOrId("items")
		if err != nil {
			return err
		}
		items.Fields.RemoveByName("guest")
		items.Fields.RemoveByName("share")
		if err := app.Save(items); err != nil {
			return err
		}
		shares, err := app.FindCollectionByNameOrId("shares")
		if err != nil {
			return err
		}
		shares.Fields.RemoveByName("can_edit")
		shares.Fields.RemoveByName("expires")
		if err := app.Save(shares); err != nil {
			return err
		}
		settings := app.Settings()
		settings.RateLimits.Rules = slices.DeleteFunc(settings.RateLimits.Rules, func(r core.RateLimitRule) bool {
			return slices.ContainsFunc(guestRateLimits, func(g core.RateLimitRule) bool { return g.Label == r.Label })
		})
		return app.Save(settings)
	})
}
