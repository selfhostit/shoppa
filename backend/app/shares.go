package app

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/selfhostit/shoppa/jobs"
	"github.com/selfhostit/shoppa/products"
)

// sharedBought is how long a ticked off item still shows on a shared list.
const sharedBought = 24 * time.Hour

var langs = []string{"en", "nl", "fr", "el"}

// shareLasts is how long a new link works, unless it is made for longer or
// shorter; shareLastsMost is the longest it can be made for.
const (
	shareLasts     = 15 * 24 * time.Hour
	shareLastsMost = 90 * 24 * time.Hour
)

// guestOpenItems is how many items one link can have on a list at a time, so
// a link that got around can't bury the list.
const guestOpenItems = 50

// guestNameMax is the longest name a guest can give, in characters.
const guestNameMax = 30

// sharesJob deletes links that ran out, every night.
const sharesJob = "shares"

func registerShares(app core.App) {
	app.OnRecordCreateRequest("shares").BindFunc(func(e *core.RecordRequestEvent) error {
		e.Record.Set("token", security.RandomString(32))
		e.Record.Set("by", personID(e.Auth))
		// a guest who adds and removes can tick off too
		if e.Record.GetBool("can_edit") {
			e.Record.Set("can_tick", true)
		}
		e.Record.Set("expires", shareExpires(time.Now(), e.Record.GetDateTime("expires")))
		return e.Next()
	})
	jobs.MustAdd(app, sharesJob, "20 3 * * *", deleteExpiredShares)
}

// shareExpires is when a link made now stops working: when asked, if that is
// in the future and not too far, or after shareLasts.
func shareExpires(now time.Time, asked types.DateTime) types.DateTime {
	if t := asked.Time(); !asked.IsZero() && t.After(now) && !t.After(now.Add(shareLastsMost)) {
		return asked
	}
	d, _ := types.ParseDateTime(now.Add(shareLasts))
	return d
}

// expired is whether a share's link has run out. Shares from before links
// ran out have no date and don't.
func expired(share *core.Record, now time.Time) bool {
	at := share.GetDateTime("expires")
	return !at.IsZero() && !at.Time().After(now)
}

// deleteExpiredShares deletes the links that ran out. What their guests added
// stays, with the guest's name.
func deleteExpiredShares(app core.App) error {
	gone, err := app.FindRecordsByFilter("shares", "expires != '' && expires <= {:now}", "", 0, 0,
		dbx.Params{"now": types.NowDateTime().String()})
	if err != nil {
		return err
	}
	for _, s := range gone {
		if err := app.Delete(s); err != nil {
			return err
		}
	}
	return nil
}

// The routes a guest's link uses: no account, only the token.
func registerShareRoutes(se *core.ServeEvent) {
	se.Router.GET("/api/app/shared/{token}", sharedList)
	se.Router.POST("/api/app/shared/{token}/items", sharedAdd)
	se.Router.POST("/api/app/shared/{token}/items/{id}", sharedTick)
	se.Router.PATCH("/api/app/shared/{token}/items/{id}", sharedEdit)
	se.Router.DELETE("/api/app/shared/{token}/items/{id}", sharedRemove)
	se.Router.GET("/api/app/shared/{token}/catalogue", sharedCatalogue)
	se.Router.GET("/api/app/shared/{token}/search", sharedSearch)
	se.Router.GET("/api/app/shared/{token}/barcode/{code}", sharedBarcode)
}

// SharedItem is an item as a guest sees it: no one's names, no ids of people.
// What was added through the same link is theirs (mine), with the name the
// guest gave, and they can take it off again.
type SharedItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Quantity string `json:"quantity"`
	Note     string `json:"note"`
	Checked  bool   `json:"checked"`
	Mine     bool   `json:"mine,omitempty"`
	Guest    string `json:"guest,omitempty"`
	// the catalogue item and exact product it is, for its icon, section and
	// photo, as the household sees them
	Generic string         `json:"generic"`
	Product *SharedProduct `json:"product,omitempty"`
}

// SharedProduct is an exact product on a shared list: what tells it apart, and
// what finds its section. Open Food Facts data, nothing of the household's.
type SharedProduct struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	NameNL     string `json:"name_nl"`
	NameFR     string `json:"name_fr"`
	Brand      string `json:"brand"`
	Quantity   string `json:"quantity"`
	Categories string `json:"categories"`
	ImageURL   string `json:"image_url"`
}

func sharedProduct(p *core.Record) *SharedProduct {
	return &SharedProduct{
		ID:         p.Id,
		Name:       p.GetString("name"),
		NameNL:     p.GetString("name_nl"),
		NameFR:     p.GetString("name_fr"),
		Brand:      p.GetString("brand"),
		Quantity:   p.GetString("quantity"),
		Categories: p.GetString("categories"),
		ImageURL:   p.GetString("image_url"),
	}
}

// SharedList is a list as a guest sees it.
type SharedList struct {
	Name    string         `json:"name"`
	Kind    string         `json:"kind"`
	CanTick bool           `json:"can_tick"`
	CanEdit bool           `json:"can_edit"`
	Expires types.DateTime `json:"expires"`
	Items   []SharedItem   `json:"items"`
}

// findShare is the share a token opens, or a not found error.
func findShare(e *core.RequestEvent) (*core.Record, error) {
	token := e.Request.PathValue("token")
	if len(token) < 32 {
		return nil, e.NotFoundError("This link doesn't work anymore.", nil)
	}
	share, err := e.App.FindFirstRecordByData("shares", "token", token)
	if err != nil {
		return nil, e.NotFoundError("This link doesn't work anymore.", err)
	}
	if expired(share, time.Now()) {
		return nil, e.NotFoundError("This link doesn't work anymore.", nil)
	}
	return share, nil
}

// guestLang is the language a guest asked to see item names in, or English.
func guestLang(lang string) string {
	if !slices.Contains(langs, lang) {
		return "en"
	}
	return lang
}

// sharedItem is an item as the guest of a share sees it.
func sharedItem(app core.App, share, item *core.Record, lang string) SharedItem {
	out := SharedItem{
		ID:       item.Id,
		Name:     itemName(app, item, lang),
		Quantity: item.GetString("quantity"),
		Note:     item.GetString("note"),
		Checked:  item.GetBool("checked"),
		Generic:  item.GetString("generic"),
	}
	if id := item.GetString("product"); id != "" {
		if p, err := app.FindRecordById("products", id); err == nil {
			out.Product = sharedProduct(p)
		}
	}
	if item.GetString("share") == share.Id {
		out.Mine = true
		out.Guest = item.GetString("guest")
	}
	return out
}

// sharedList shows a shared list: what is still to buy, and what was bought
// in the last day, with names in the language asked for.
func sharedList(e *core.RequestEvent) error {
	share, err := findShare(e)
	if err != nil {
		return err
	}
	list, err := e.App.FindRecordById("lists", share.GetString("list"))
	if err != nil {
		return e.NotFoundError("This link doesn't work anymore.", err)
	}
	lang := guestLang(e.Request.URL.Query().Get("lang"))
	since := types.NowDateTime().Add(-sharedBought).String()
	records, err := e.App.FindRecordsByFilter("items",
		"list = {:list} && (checked = false || checked_at >= {:since})", "created", 0, 0,
		dbx.Params{"list": list.Id, "since": since})
	if err != nil {
		return err
	}
	out := SharedList{
		Name:    list.GetString("name"),
		Kind:    list.GetString("kind"),
		CanTick: share.GetBool("can_tick"),
		CanEdit: share.GetBool("can_edit"),
		Expires: share.GetDateTime("expires"),
		Items:   make([]SharedItem, len(records)),
	}
	for i, r := range records {
		out.Items[i] = sharedItem(e.App, share, r, lang)
	}
	return e.JSON(http.StatusOK, out)
}

// sharedTick ticks an item off, or puts it back, for a guest whose link lets
// them.
func sharedTick(e *core.RequestEvent) error {
	share, err := findShare(e)
	if err != nil {
		return err
	}
	if !share.GetBool("can_tick") {
		return e.ForbiddenError("This link only shows the list.", nil)
	}
	var in struct {
		Checked bool `json:"checked"`
	}
	if err := e.BindBody(&in); err != nil {
		return e.BadRequestError("That doesn't look right.", err)
	}
	item, err := e.App.FindRecordById("items", e.Request.PathValue("id"))
	if err != nil || item.GetString("list") != share.GetString("list") {
		return e.NotFoundError("That item is gone.", err)
	}
	if item.GetBool("checked") == in.Checked {
		return e.NoContent(http.StatusNoContent)
	}
	item.Set("checked", in.Checked)
	item.Set("checked_by", "")
	item.Set("claimed_by", "")
	if in.Checked {
		item.Set("checked_at", types.NowDateTime())
	}
	if err := e.App.Save(item); err != nil {
		return e.BadRequestError("That item can't be saved.", err)
	}
	if in.Checked {
		if err := addPurchase(e.App, item, ""); err != nil {
			e.App.Logger().Error("saving a purchase", "item", item.Id, "error", err)
		}
	}
	return e.NoContent(http.StatusNoContent)
}

// guestItem is what a guest sends to put something on the list: what they
// typed, and the name they go by.
type guestItem struct {
	Name     string `json:"name"`
	Generic  string `json:"generic"`
	Product  string `json:"product"`
	Quantity string `json:"quantity"`
	Note     string `json:"note"`
	Guest    string `json:"guest"`
	Lang     string `json:"lang"`
}

// sharedAdd puts something on the list for a guest whose link lets them add:
// an exact product or catalogue item they picked, or what they typed, which
// becomes the catalogue item it names, as for the household. When the list has it
// already, it stays as it is, unless it was ticked off: then it comes back as
// the guest's.
func sharedAdd(e *core.RequestEvent) error {
	share, err := editShare(e)
	if err != nil {
		return err
	}
	var in guestItem
	if err := e.BindBody(&in); err != nil {
		return e.BadRequestError("That doesn't look right.", err)
	}
	guest := strings.Join(strings.Fields(in.Guest), " ")
	if guest == "" {
		return e.BadRequestError("Say who you are first.", nil)
	}
	if utf8.RuneCountInString(guest) > guestNameMax {
		return e.BadRequestError("That name is too long.", nil)
	}
	listID := share.GetString("list")
	lang := guestLang(in.Lang)
	name := strings.Join(strings.Fields(in.Name), " ")
	var product, generic *core.Record
	if in.Product != "" {
		if product, err = e.App.FindRecordById("products", in.Product); err != nil {
			return e.NotFoundError("That product is gone.", err)
		}
	} else if in.Generic != "" {
		if generic, err = e.App.FindRecordById("generics", in.Generic); err != nil {
			return e.NotFoundError("That item is gone.", err)
		}
	} else {
		generic = matchGeneric(e.App, itemKey(name), lang, listKind(e.App, listID))
	}
	by := adder{share: share.Id, guest: guest}
	item, created, news, err := findOrNewItem(e.App, listID, name, product, generic, lang, by, "")
	if errors.Is(err, errNothingTyped) {
		return e.BadRequestError("Type what you need.", nil)
	} else if err != nil {
		return err
	}
	if news {
		open, err := e.App.CountRecords("items",
			dbx.HashExp{"share": share.Id, "checked": false})
		if err != nil {
			return err
		}
		if open >= guestOpenItems {
			return e.BadRequestError("That's a lot already. Ask before you add more.", nil)
		}
		item.Set("quantity", strings.TrimSpace(in.Quantity))
		item.Set("note", strings.TrimSpace(in.Note))
		if err := e.App.Save(item); err != nil {
			return e.BadRequestError("That item can't be saved.", err)
		}
		notices.addedBy(e.App, item, by)
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	return e.JSON(status, sharedItem(e.App, share, item, lang))
}

// sharedRemove takes an item off the list for a guest whose link lets them
// add, when they added it themselves, through this link.
func sharedRemove(e *core.RequestEvent) error {
	share, err := findShare(e)
	if err != nil {
		return err
	}
	if !share.GetBool("can_edit") {
		return e.ForbiddenError("This link can't change the list.", nil)
	}
	item, err := e.App.FindRecordById("items", e.Request.PathValue("id"))
	if err != nil || item.GetString("list") != share.GetString("list") {
		return e.NotFoundError("That item is gone.", err)
	}
	if item.GetString("share") != share.Id {
		return e.ForbiddenError("You can only take off what you put on the list.", nil)
	}
	if err := e.App.Delete(item); err != nil {
		return e.BadRequestError("That item can't be taken off.", err)
	}
	return e.NoContent(http.StatusNoContent)
}

// guestEdit is a new quantity or note for something a guest added.
type guestEdit struct {
	Quantity *string `json:"quantity"`
	Note     *string `json:"note"`
}

// sharedEdit changes the quantity or note of something a guest added through
// this link.
func sharedEdit(e *core.RequestEvent) error {
	share, err := findShare(e)
	if err != nil {
		return err
	}
	if !share.GetBool("can_edit") {
		return e.ForbiddenError("This link can't change the list.", nil)
	}
	var in guestEdit
	if err := e.BindBody(&in); err != nil {
		return e.BadRequestError("That doesn't look right.", err)
	}
	item, err := e.App.FindRecordById("items", e.Request.PathValue("id"))
	if err != nil || item.GetString("list") != share.GetString("list") {
		return e.NotFoundError("That item is gone.", err)
	}
	if item.GetString("share") != share.Id {
		return e.ForbiddenError("You can only change what you put on the list.", nil)
	}
	if in.Quantity != nil {
		item.Set("quantity", strings.TrimSpace(*in.Quantity))
	}
	if in.Note != nil {
		item.Set("note", strings.TrimSpace(*in.Note))
	}
	if err := e.App.Save(item); err != nil {
		return e.BadRequestError("That item can't be saved.", err)
	}
	return e.JSON(http.StatusOK, sharedItem(e.App, share, item, guestLang(e.Request.URL.Query().Get("lang"))))
}

// SharedCatalogue is what a guest's phone needs to show a list as the
// household sees it: the catalogue items of its kind, with their icons and
// sections, and the sections and icons the household picked.
type SharedCatalogue struct {
	Kind         string         `json:"kind"`
	Generics     []*core.Record `json:"generics"`
	Choices      []*core.Record `json:"choices"`
	SectionIcons []*core.Record `json:"section_icons"`
}

// sharedCatalogue sends the catalogue of a shared list's kind, to any link.
func sharedCatalogue(e *core.RequestEvent) error {
	share, err := findShare(e)
	if err != nil {
		return err
	}
	kind := listKind(e.App, share.GetString("list"))
	generics, err := e.App.FindAllRecords("generics", dbx.HashExp{"kind": kind})
	if err != nil {
		return err
	}
	choices, err := e.App.FindAllRecords("item_choices")
	if err != nil {
		return err
	}
	icons, err := e.App.FindAllRecords("section_icons")
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, SharedCatalogue{
		Kind:         kind,
		Generics:     orEmpty(generics),
		Choices:      orEmpty(choices),
		SectionIcons: orEmpty(icons),
	})
}

// orEmpty is records, or an empty list rather than none, so it reads as [].
func orEmpty(records []*core.Record) []*core.Record {
	if records == nil {
		return []*core.Record{}
	}
	return records
}

// editShare is the share of a link that lets its guest add, or an error.
func editShare(e *core.RequestEvent) (*core.Record, error) {
	share, err := findShare(e)
	if err != nil {
		return nil, err
	}
	if !share.GetBool("can_edit") {
		return nil, e.ForbiddenError("This link can't add to the list.", nil)
	}
	return share, nil
}

// guestSearchMost is how many products a guest's search sends.
const guestSearchMost = 8

// sharedSearch finds products for what a guest types, for a link that lets
// them add.
func sharedSearch(e *core.RequestEvent) error {
	if _, err := editShare(e); err != nil {
		return err
	}
	q := e.Request.URL.Query()
	found, err := products.Search(e.App, q.Get("q"), guestLang(q.Get("lang")), guestSearchMost)
	if err != nil {
		return e.InternalServerError("", err)
	}
	out := make([]*SharedProduct, len(found))
	for i, p := range found {
		out[i] = sharedProduct(p)
	}
	return e.JSON(http.StatusOK, out)
}

// sharedBarcode finds the product a guest scanned, for a link that lets them
// add.
func sharedBarcode(e *core.RequestEvent) error {
	if _, err := editShare(e); err != nil {
		return err
	}
	p, err := products.Lookup(e.App, e.Request.PathValue("code"))
	if errors.Is(err, products.ErrUnknown) {
		return e.NotFoundError("That barcode isn't in Open Food Facts yet.", err)
	}
	if err != nil {
		return e.Error(http.StatusBadGateway, "Open Food Facts can't be reached right now.", err)
	}
	return e.JSON(http.StatusOK, sharedProduct(p))
}
