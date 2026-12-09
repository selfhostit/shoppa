package app_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/selfhostit/shoppa/app"
)

func TestSharingAListWithAGuest(t *testing.T) {
	a := newApp(t)
	defer a.Cleanup()
	ada, token := addUser(t, a, "ada@example.com", "owner")
	list := newList(t, a, "Groceries")
	other := newList(t, a, "Camping")
	melk := send(t, a, http.StatusCreated, http.MethodPost, "/api/app/items", token, `{"list":"`+list+`","name":"Melk","quantity":"2×"}`)
	tent := send(t, a, http.StatusCreated, http.MethodPost, "/api/app/items", token, `{"list":"`+other+`","name":"Tent"}`)

	view := send(t, a, http.StatusOK, http.MethodPost, "/api/collections/shares/records", token,
		`{"list":"`+list+`","token":"mine","by":""}`)
	if tok := view["token"].(string); len(tok) != 32 || view["by"] != ada.Id {
		t.Fatalf("share %v", view)
	}
	guest := func(want int, method, url, body string) map[string]any {
		t.Helper()
		return send(t, a, want, method, url, "", body)
	}
	viewURL := "/api/app/shared/" + view["token"].(string)

	// the guest sees the list, in their language, and nothing about people
	got := guest(http.StatusOK, http.MethodGet, viewURL+"?lang=fr", "")
	items := got["items"].([]any)
	if got["name"] != "Groceries" || got["can_tick"] != false || len(items) != 1 {
		t.Fatalf("shared %v", got)
	}
	if it := items[0].(map[string]any); it["name"] != "Lait" || it["quantity"] != "2×" || it["added_by"] != nil {
		t.Errorf("item %v", it)
	}
	// a view-only link doesn't tick
	guest(http.StatusForbidden, http.MethodPost, viewURL+"/items/"+melk["id"].(string), `{"checked":true}`)

	tick := send(t, a, http.StatusOK, http.MethodPost, "/api/collections/shares/records", token,
		`{"list":"`+list+`","can_tick":true}`)
	tickURL := "/api/app/shared/" + tick["token"].(string)
	noContent(t, a, http.MethodPost, tickURL+"/items/"+melk["id"].(string), `{"checked":true}`)
	if r, _ := a.FindRecordById("items", melk["id"].(string)); !r.GetBool("checked") {
		t.Error("the guest's tick didn't stick")
	}
	if n, _ := a.CountRecords("purchases"); n != 1 {
		t.Errorf("%d purchases", n)
	}
	// only on the shared list, with a real token
	guest(http.StatusNotFound, http.MethodPost, tickURL+"/items/"+tent["id"].(string), `{"checked":true}`)
	guest(http.StatusNotFound, http.MethodGet, "/api/app/shared/nope", "")

	// deleting the share stops the link
	r, _ := a.FindRecordById("shares", view["id"].(string))
	if err := a.Delete(r); err != nil {
		t.Fatal(err)
	}
	guest(http.StatusNotFound, http.MethodGet, viewURL, "")
}

func noContent(t *testing.T, a *tests.TestApp, method, url, body string) {
	t.Helper()
	(&tests.ApiScenario{
		Method: method, URL: url, Body: strings.NewReader(body),
		ExpectedStatus:        http.StatusNoContent,
		TestAppFactory:        func(testing.TB) *tests.TestApp { return a },
		DisableTestAppCleanup: true,
	}).Test(t)
}

func TestAGuestAddsAndRemoves(t *testing.T) {
	sent := app.CatchPush(t)
	a := newApp(t)
	defer a.Cleanup()
	anna, token := addUser(t, a, "anna@example.com", "owner")
	named(t, a, anna, "Anna", "en")
	list := newList(t, a, "Groceries")
	melk := send(t, a, http.StatusCreated, http.MethodPost, "/api/app/items", token, `{"list":"`+list+`","name":"Melk"}`)
	app.FlushNotices(a)

	edit := send(t, a, http.StatusOK, http.MethodPost, "/api/collections/shares/records", token,
		`{"list":"`+list+`","can_edit":true}`)
	if edit["can_tick"] != true {
		t.Errorf("an edit link ticks off too: %v", edit)
	}
	url := "/api/app/shared/" + edit["token"].(string)
	guest := func(want int, method, url, body string) map[string]any {
		t.Helper()
		return send(t, a, want, method, url, "", body)
	}
	if got := guest(http.StatusOK, http.MethodGet, url, ""); got["can_edit"] != true || got["expires"] == "" {
		t.Errorf("shared %v", got)
	}

	// a guest says who they are
	guest(http.StatusBadRequest, http.MethodPost, url+"/items", `{"name":"Brood","guest":"  "}`)
	guest(http.StatusBadRequest, http.MethodPost, url+"/items",
		`{"name":"Brood","guest":"`+strings.Repeat("o", 31)+`"}`)
	guest(http.StatusBadRequest, http.MethodPost, url+"/items", `{"name":" ","guest":"Oma"}`)

	// what they add is a generic like the household's, and theirs
	bread := guest(http.StatusCreated, http.MethodPost, url+"/items",
		`{"name":"brood","quantity":"2×","guest":" Oma ","lang":"en"}`)
	if bread["name"] != "Bread" || bread["mine"] != true || bread["guest"] != "Oma" {
		t.Fatalf("added %v", bread)
	}
	r, err := a.FindRecordById("items", bread["id"].(string))
	if err != nil || r.GetString("guest") != "Oma" || r.GetString("share") != edit["id"] ||
		r.GetString("added_by") != "" || r.GetString("generic") == "" || r.GetString("quantity") != "2×" {
		t.Fatalf("saved %v %v", r, err)
	}
	// the household's item stays as it is, and stays the household's
	got := guest(http.StatusOK, http.MethodPost, url+"/items", `{"name":"Melk","note":"mine now","guest":"Oma"}`)
	if got["id"] != melk["id"] || got["mine"] == true || got["note"] != "" {
		t.Errorf("melk %v", got)
	}
	guest(http.StatusForbidden, http.MethodDelete, url+"/items/"+melk["id"].(string), "")

	// the household hears from the guest, marked as a guest
	guest(http.StatusCreated, http.MethodPost, url+"/items", `{"name":"Verjaardagstaart","guest":"Oma"}`)
	app.FlushNotices(a)
	if got := sent(); len(got) != 1 || got[0].User != anna.Id ||
		got[0].Msg.Title != "Oma (guest) added 2 items to Groceries" {
		t.Errorf("sent %+v", got)
	}

	// and they take off what they added
	noContent(t, a, http.MethodDelete, url+"/items/"+bread["id"].(string), "")
	if _, err := a.FindRecordById("items", bread["id"].(string)); err == nil {
		t.Error("the bread is still on the list")
	}

	// links that only look or tick off don't add or remove
	tick := send(t, a, http.StatusOK, http.MethodPost, "/api/collections/shares/records", token,
		`{"list":"`+list+`","can_tick":true}`)
	tickURL := "/api/app/shared/" + tick["token"].(string)
	guest(http.StatusForbidden, http.MethodPost, tickURL+"/items", `{"name":"Kaas","guest":"Oma"}`)
	guest(http.StatusForbidden, http.MethodDelete, tickURL+"/items/"+melk["id"].(string), "")
}

func TestAGuestCantBuryTheList(t *testing.T) {
	a := newApp(t)
	defer a.Cleanup()
	_, token := addUser(t, a, "anna@example.com", "owner")
	list := newList(t, a, "Groceries")
	edit := send(t, a, http.StatusOK, http.MethodPost, "/api/collections/shares/records", token,
		`{"list":"`+list+`","can_edit":true}`)
	items, err := a.FindCollectionByNameOrId("items")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 50 {
		r := core.NewRecord(items)
		r.Set("list", list)
		r.Set("name", fmt.Sprintf("Thing %d", i))
		r.Set("share", edit["id"])
		r.Set("guest", "Spam")
		if err := a.Save(r); err != nil {
			t.Fatal(err)
		}
	}
	send(t, a, http.StatusBadRequest, http.MethodPost, "/api/app/shared/"+edit["token"].(string)+"/items", "",
		`{"name":"One more","guest":"Spam"}`)
}

func TestGuestLinksRunOut(t *testing.T) {
	a := newApp(t)
	defer a.Cleanup()
	_, token := addUser(t, a, "anna@example.com", "owner")
	list := newList(t, a, "Groceries")
	newShare := func(expires string) *core.Record {
		t.Helper()
		got := send(t, a, http.StatusOK, http.MethodPost, "/api/collections/shares/records", token,
			`{"list":"`+list+`","can_edit":true,"expires":"`+expires+`"}`)
		r, err := a.FindRecordById("shares", got["id"].(string))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	within := func(r *core.Record, d time.Duration) {
		t.Helper()
		if got := time.Until(r.GetDateTime("expires").Time()); got < d-time.Hour || got > d+time.Hour {
			t.Errorf("expires in %v, want %v", got, d)
		}
	}
	// fifteen days unless asked, and never in the past or too far ahead
	within(newShare(""), 15*24*time.Hour)
	within(newShare("2020-01-01 00:00:00.000Z"), 15*24*time.Hour)
	within(newShare(time.Now().AddDate(1, 0, 0).UTC().Format(types.DefaultDateLayout)), 15*24*time.Hour)
	within(newShare(time.Now().Add(48*time.Hour).UTC().Format(types.DefaultDateLayout)), 48*time.Hour)

	old := newShare("")
	url := "/api/app/shared/" + old.GetString("token")
	cake := send(t, a, http.StatusCreated, http.MethodPost, url+"/items", "", `{"name":"Taart","guest":"Oma"}`)
	old.Set("expires", time.Now().Add(-time.Minute))
	if err := a.Save(old); err != nil {
		t.Fatal(err)
	}
	send(t, a, http.StatusNotFound, http.MethodGet, url, "", "")

	// links from before they ran out keep working
	never := newShare("")
	never.Set("expires", "")
	if err := a.Save(never); err != nil {
		t.Fatal(err)
	}
	send(t, a, http.StatusOK, http.MethodGet, "/api/app/shared/"+never.GetString("token"), "", "")

	// the nightly job deletes what ran out; what the guest added stays theirs
	if err := app.DeleteExpiredShares(a); err != nil {
		t.Fatal(err)
	}
	if _, err := a.FindRecordById("shares", old.Id); err == nil {
		t.Error("the share that ran out is still there")
	}
	if _, err := a.FindRecordById("shares", never.Id); err != nil {
		t.Error("the share without an expiry is gone")
	}
	r, err := a.FindRecordById("items", cake["id"].(string))
	if err != nil || r.GetString("guest") != "Oma" || r.GetString("share") != "" {
		t.Errorf("the guest's item: %v %v", r, err)
	}
}

func TestAGuestFindsScansAndChanges(t *testing.T) {
	a := newApp(t)
	defer a.Cleanup()
	_, token := addUser(t, a, "anna@example.com", "owner")
	list := newList(t, a, "Groceries")
	boni := newProduct(t, a, "5410000000001", "Halfvolle melk", "Lait demi-écrémé")
	brood := send(t, a, http.StatusCreated, http.MethodPost, "/api/app/items", token, `{"list":"`+list+`","name":"Brood"}`)
	newShare := func(body string) string {
		t.Helper()
		got := send(t, a, http.StatusOK, http.MethodPost, "/api/collections/shares/records", token,
			`{"list":"`+list+`",`+body+`}`)
		return "/api/app/shared/" + got["token"].(string)
	}
	edit, view := newShare(`"can_edit":true`), newShare(`"can_tick":true`)
	guest := func(want int, method, url, body string, content ...string) {
		t.Helper()
		(&tests.ApiScenario{
			Method: method, URL: url, Body: strings.NewReader(body),
			ExpectedStatus:        want,
			ExpectedContent:       content,
			TestAppFactory:        func(testing.TB) *tests.TestApp { return a },
			DisableTestAppCleanup: true,
		}).Test(t)
	}

	// any link gets the catalogue of the list's kind, to show it as the household does
	guest(http.StatusOK, http.MethodGet, view+"/catalogue", "", `"kind":"groceries"`, `"name_nl":"Brood"`, `"choices":[]`, `"section_icons":[]`)
	// the list says what each item is
	guest(http.StatusOK, http.MethodGet, view, "", `"generic":"`+brood["generic"].(string)+`"`)

	// a link that adds searches and scans; others don't
	guest(http.StatusOK, http.MethodGet, edit+"/search?q=melk&lang=fr", "", `"id":"`+boni.Id+`"`, `"brand":"Boni"`)
	guest(http.StatusForbidden, http.MethodGet, view+"/search?q=melk", "", `"status":403`)
	guest(http.StatusOK, http.MethodGet, edit+"/barcode/5410000000001", "", `"id":"`+boni.Id+`"`)
	guest(http.StatusNotFound, http.MethodGet, edit+"/barcode/abc", "", `"status":404`)
	guest(http.StatusForbidden, http.MethodGet, view+"/barcode/5410000000001", "", `"status":403`)

	// and puts the exact product on the list, named in their language
	milk := send(t, a, http.StatusCreated, http.MethodPost, edit+"/items", "",
		`{"product":"`+boni.Id+`","guest":"Oma","lang":"fr"}`)
	if milk["name"] != "Lait demi-écrémé" || milk["mine"] != true {
		t.Fatalf("added %v", milk)
	}
	if p, _ := milk["product"].(map[string]any); p == nil || p["id"] != boni.Id || p["brand"] != "Boni" {
		t.Errorf("product %v", milk["product"])
	}
	send(t, a, http.StatusNotFound, http.MethodPost, edit+"/items", "", `{"product":"nope","guest":"Oma"}`)
	// a catalogue item they picked that is on the list already stays the household's
	if got := send(t, a, http.StatusOK, http.MethodPost, edit+"/items", "",
		`{"generic":"`+brood["generic"].(string)+`","guest":"Oma"}`); got["id"] != brood["id"] || got["mine"] == true {
		t.Errorf("bread %v", got)
	}

	// they change the quantity and note of what they added, not of the rest
	got := send(t, a, http.StatusOK, http.MethodPatch, edit+"/items/"+milk["id"].(string), "",
		`{"quantity":"2×","note":" the blue one "}`)
	if got["quantity"] != "2×" || got["note"] != "the blue one" {
		t.Errorf("changed %v", got)
	}
	send(t, a, http.StatusForbidden, http.MethodPatch, edit+"/items/"+brood["id"].(string), "", `{"note":"x"}`)
	send(t, a, http.StatusForbidden, http.MethodPatch, view+"/items/"+milk["id"].(string), "", `{"note":"x"}`)
}
