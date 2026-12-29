// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIntegratedSession(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "world.db"), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k := range r.Header {
			if strings.HasPrefix(k, "X-Fixture") {
				t.Error("lab header", k)
			}
		}
		switch r.URL.Path {
		case "/internal/accounts/v1/resolve-player-context":
			var request struct {
				IDs  []uint32 `json:"profile_ids"`
				Omit bool     `json:"omit_friends"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if len(request.IDs) > 0 {
				if !request.Omit || len(request.IDs) != 2 || request.IDs[0] != 43 {
					t.Error("profile scope", request)
				}
				json.NewEncoder(w).Encode(Object{"valid": true, "pvid": 42, "world_context": Object{"world_id": 1, "pvid": 42, "vip_exp": 27, "profile_vip": Object{"43": 16}, "synthetic_profiles": []uint32{}}})
				return
			}
			json.NewEncoder(w).Encode(Object{"valid": true, "pvid": 42, "display_name": "Player", "welcome_fuel_claimed": true, "world_context": Object{"world_id": 1, "pvid": 42, "friend_vip": Object{"43": 16, "44": 19}, "vip_exp": 27, "country_code": "JP",
				"activity_clock": Object{"offset_seconds": 32400, "boundaries_utc": []int64{100, 200, 300, 400, 500}}}})
		case "/internal/accounts/v1/world-ready":
			json.NewEncoder(w).Encode(Object{"world_id": 1, "validation_version": 3})
		default:
			w.WriteHeader(404)
		}
	}))
	defer pv.Close()
	i := Integration{store: s, world: 1, client: pv.Client(), origin: pv.URL}
	for _, want := range []int{503, 200, 503} {
		w := httptest.NewRecorder()
		i.Ready(w, httptest.NewRequest("GET", "/readyz", nil))
		if w.Code != want {
			t.Fatal(w.Code)
		}
		if i.admit {
			i.world = 2
		}
		i.admit = true
	}
	if _, e := i.Validate(t.Context(), 42, "sample"); e == nil {
		t.Fatal("wrong world")
	}
	i.world = 1
	who, e := i.Validate(context.WithValue(t.Context(), privateContacts{}, true), 42, "sample")
	if e != nil || *who.VIP != 27 || who.WelcomeFuel != nil || who.Country != "JP" || who.Clock == nil || who.Clock.Offset != 32400 || who.Clock.Ends[4] != 500 {
		t.Fatal(who, e)
	}
	_, e = s.apply(t.Context(), 43, func(*Player, int64) Reply { return ok(nil) })
	if e != nil {
		t.Fatal(e)
	}
	if e = s.loadPeers(t.Context(), &who, "/world/GetUserDetail", "[43,44]"); e != nil || len(who.Peers) != 1 || who.Peers[43].Supply.veteranXP() != 16 {
		t.Fatal(e, who.Peers)
	}
	public, err := i.Validate(context.WithValue(t.Context(), requestedProfiles{}, []uint32{43, 44}), 42, "sample")
	if err != nil || len(public.Friends) != 0 {
		t.Fatal("profile became a friend", public, err)
	}
	if err := s.loadPeers(t.Context(), &public, "/world/GetUserDetail", "[43,44]"); err != nil {
		t.Fatal(err)
	}
	rows := fresh(42, 1).route("/world/GetUserDetail", url.Values{"list": {"[43,44]"}}, public, 0).Data.([]Object)
	if len(rows) != 1 || rows[0]["ref_id_leader"] != "009" {
		t.Fatal(rows)
	}
}

func TestFrozenNPCDetails(t *testing.T) {
	p := &Player{PVID: 42}
	var vip uint32
	who := Identity{VIP: &vip, PeerVIP: map[uint32]uint32{44: 9}}
	get := func() []Object {
		form := url.Values{"list": {"[1,2,2,3,4,5,6,7,44,810001,810101]"}}
		return p.route("/world/GetUserDetail", form, who, 0).Data.([]Object)
	}
	if len(get()) != 0 {
		t.Fatal("unconfigured world supplied fixture profiles")
	}
	who.NPCProfiles = true
	who.AllowedNPC = []uint32{2, 3, 5, 6, 810001}
	rows := get()
	if len(rows) != 5 || rows[0]["pvid"] != uint32(2) || rows[3]["pvid"] != uint32(6) || rows[4]["pvid"] != uint32(810001) {
		t.Fatal("unexpected guild projection", rows)
	}
	p.Guild.Blitz.Field = &blitzField{Joined: 100}
	if rows = get(); len(rows) != 5 || rows[4]["pvid"] != uint32(810001) {
		t.Fatal("Blitz changed the permanent Ranger profile")
	}
	who.PeerVIP[2] = 0
	if rows = get(); len(rows) != 4 || rows[0]["pvid"] != uint32(3) {
		t.Fatal("missing friend save was replaced by NPC")
	}
}

func TestPrivateWorldCallbacks(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "world.db"), time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	i := Integration{store: s, world: 1, identity: "spiffe://example/mail", transport: "spiffe://example/transport"}
	h := i.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	post := func(uri, path, body string, want int) string {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if uri != "" {
			u, _ := url.Parse(uri)
			leaf := &x509.Certificate{URIs: []*url.URL{u}}
			r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}, PeerCertificates: []*x509.Certificate{leaf}}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d wanted %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	const summary = "/internal/world/v1/summary"
	const query = `{"world_id":1,"pvid":42}`
	post("", summary, query, 403)
	post(i.transport, summary, query, 403)
	post(i.identity, "/world/Login", "", 403)
	post(i.transport, "/world/Login", "", 204)
	if !strings.Contains(post(i.identity, summary, query, 200), `"exists":false`) {
		t.Fatal("missing save")
	}
	_, e = s.apply(t.Context(), 42, func(p *Player, _ int64) Reply { p.Free = 47; return ok(nil) })
	if e != nil {
		t.Fatal(e)
	}
	const preview = `{"world_id":1,"pvid":42,"supply_preview":true}`
	post(i.identity, summary, preview, 409)
	s.SuppliesEnabled = true
	post(i.transport, summary, preview, 403)
	if got := post(i.identity, summary, preview, 200); !strings.Contains(got, `"enabled":true`) || !strings.Contains(got, `"exists":true`) {
		t.Fatal(got)
	}
	const batch = `{"world_id":1,"candidate_ids":[42,43,42]}`
	post(i.transport, summary, batch, 403)
	post(i.identity, summary, `{"world_id":2,"candidate_ids":[42]}`, 400)
	post(i.identity, summary, `{"world_id":1,"candidate_ids":[42],"pvid":42}`, 400)
	if got := post(i.identity, summary, batch, 200); !strings.Contains(got, `"eligible_ids":[42]`) {
		t.Fatal(got)
	}
	const grant = "/internal/mail/v1/grants"
	body := `{"world_id":1,"pvid":42,"grant_id":"` + strings.Repeat("a", 48) + `","item_list":[{"code":"local_ap_coupon","quantity":5}]}`
	post(i.identity, grant, strings.Replace(body, "local_ap_coupon", "unknown", 1), 503)
	for range 2 {
		post(i.identity, grant, body, 200)
	}
	p, e := saved(t.Context(), s.db, 42)
	if e != nil {
		t.Fatal(e)
	}
	total := 0
	for _, item := range p.Items {
		if item.Ref == "local_ap_coupon" {
			total += item.Qty
		}
	}
	if total != 5 || !strings.Contains(post(i.identity, summary, query, 200), `"free_manda":47`) {
		t.Fatal(total)
	}

	// FMD1 is a wallet credit. A failed mixed grant must not credit the
	// wallet, and retries of the same successful grant must be harmless.
	money := strings.Replace(body, strings.Repeat("a", 48), strings.Repeat("b", 48), 1)
	money = strings.Replace(money, `"local_ap_coupon","quantity":5`, `"FMD1","quantity":300`, 1)
	post(i.identity, grant, strings.Replace(money, "300", "2147483647", 1), 503)
	post(i.identity, grant, strings.Replace(money, "]", `,{"code":"unknown","quantity":1}]`, 1), 503)
	post(i.transport, grant, money, 403)
	for range 2 {
		post(i.identity, grant, money, 200)
	}
	post(i.identity, grant, strings.Replace(money, "300", "301", 1), 503)
	p, e = saved(t.Context(), s.db, 42)
	if e != nil || p.Free != 347 || !strings.Contains(post(i.identity, summary, query, 200), `"free_manda":347`) {
		t.Fatal("incorrect world balance after grant retries")
	}
	for _, item := range p.Items {
		if item.Ref == "FMD1" {
			t.Fatal("Manda stored as an inventory stack")
		}
	}
}

func TestIntegratedVeteranClaim(t *testing.T) {
	s := server(t, ":memory:")
	const claim = "/supply/LoginBonusReward"
	var attempts int
	pv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/accounts/v1/resolve-player-context":
			json.NewEncoder(w).Encode(Object{"valid": true, "pvid": 42, "world_context": Object{"pvid": 42, "world_id": 1, "vip_exp": 40}})
		case "/internal/accounts/v1/daily-veteran":
			var body Object
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["pvid"] != float64(42) || body["otp"] != "synthetic" || body["reward_day"] != "2027-01-15" || len(body) != 3 {
				t.Error("invalid claim")
			}
			attempts++
			if attempts == 1 {
				w.WriteHeader(503)
				return
			}
			json.NewEncoder(w).Encode(pair(40, 60))
		default:
			t.Error("unexpected PV call")
			w.WriteHeader(404)
		}
	}))
	defer pv.Close()
	i := Integration{store: s.Store, world: 1, client: pv.Client(), origin: pv.URL}
	s.Validate = i.Validate
	call(t, s, claim, 42, 2001, "target_cnt", "2")
	call(t, s, claim, 42, 6, "target_cnt", "1")
	out := call(t, s, claim, 42, 1, "target_cnt", "1").(Object)
	xp := out["reward"].(Object)["user"].(Object)["vip_exp"].(Object)
	if xp["prev"] != float64(40) || xp["cur"] != float64(60) {
		t.Fatal(xp)
	}
	call(t, s, claim, 42, 2001, "target_cnt", "1")
	if attempts != 2 {
		t.Fatal(attempts)
	}
}
