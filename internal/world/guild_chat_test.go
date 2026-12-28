// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestLiveGuild(t *testing.T) {
	now := time.Unix(1767225900, 0)
	ctx := t.Context()
	s, e := Open(":memory:", func() time.Time { return now })
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	join := func(id uint32, g int) chatMember {
		var m chatMember
		_, e := s.apply(ctx, id, func(p *Player, n int64) Reply {
			p.ensureNamespace()
			p.Guild.ID = g
			p.Guild.join(n)
			m = p.chatMembership()
			return ok(nil)
		})
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	s.track = true
	owner := join(81, 11)
	if e = s.installGuildChat(ctx); e != nil {
		t.Fatal(e)
	}
	helper := join(82, 11)
	join(83, 12)
	const uri = "spiffe://local/game-chat"
	api := (&Integration{store: s, admit: true, chatIdentity: uri, world: 4}).Handler(nil)
	check := func(peer string, world int, status int) {
		r := httptest.NewRequest("POST", "/internal/world/v1/guild-membership", bytes.NewBufferString(fmt.Sprintf(`{"World":%d,"PVID":81}`, world)))
		u, _ := url.Parse(peer)
		leaf := &x509.Certificate{URIs: []*url.URL{u}}
		r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}, PeerCertificates: []*x509.Certificate{leaf}}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("membership %d wanted %d", w.Code, status)
		}
		if status == 200 {
			var got chatMember
			if json.Unmarshal(w.Body.Bytes(), &got) != nil || got != owner {
				t.Fatal("membership mismatch")
			}
		}
	}
	check(uri, 4, 200)
	check(uri, 9, 400)
	check("spiffe://local/other", 4, 403)
	job := delivery{Scheduled: now.UnixMilli(), Expires: now.Add(time.Minute).UnixMilli(), Payload: map[string]string{"type": "guild.request_fuel.v1", "pvid": "81", "world": "4", "guild": "11", "membership": owner.ID}}
	request := func() {
		if e := s.requestGuildFuel(ctx, "4", job); e != nil {
			t.Fatal(e)
		}
	}
	request()
	request()
	count := func(q string, n int) {
		var got int
		if e := s.db.QueryRow(q).Scan(&got); e != nil || got != n {
			t.Fatalf("%s got %d want %d err %v", q, got, n, e)
		}
	}
	count("SELECT count(*) FROM guild_outbox", 2)
	call := func(id uint32, path string, want int) Reply {
		f := url.Values{"request_id": {"1"}}
		r, e := s.apply(withAction(ctx, path, f), id, func(p *Player, n int64) Reply { return p.guild(path, f, n) })
		if e != nil || r.Code != want {
			t.Fatalf("%s code %d want %d err %v", path, r.Code, want, e)
		}
		return r
	}
	const help = "/guild/SupportFuel"
	call(81, help, 2001)
	call(83, help, 2001)
	call(82, help, 1)
	call(82, help, 2001)
	count("SELECT count(*) FROM fuel_help", 1)
	if journeyCounts(t, s, 81)["support_requested"] != 1 || journeyCounts(t, s, 82)["support_provided"] != 1 {
		t.Fatal("duplicate fuel event")
	}
	count("SELECT count(*) FROM guild_outbox", 4)
	count("SELECT json_extract(CAST(state AS TEXT),'$.AP') FROM players WHERE pvid=81", 62)
	count("SELECT json_extract(CAST(state AS TEXT),'$.AP') FROM players WHERE pvid=82", 50)
	count("SELECT json_extract(CAST(state AS TEXT),'$.Guild.Contribution') FROM players WHERE pvid=82", 10)
	r := call(82, "/guild/GetFuelRequests", 1)
	if r.Data.(Object)["fuel_requests"].([]Object)[0]["supported"] != 1 {
		t.Fatal("personal state lost")
	}
	// Four further helpers complete the request. A sixth receives no
	// contribution and cannot push the grant above 60, even after erasure.
	for id := uint32(84); id <= 88; id++ {
		join(id, 11)
		if id < 88 {
			call(id, help, 1)
		}
	}
	call(88, help, 2001)
	count("SELECT count(*) FROM fuel_help", 5)
	count("SELECT json_extract(CAST(state AS TEXT),'$.AP') FROM players WHERE pvid=81", 110)
	count("SELECT json_extract(CAST(state AS TEXT),'$.Guild.Contribution') FROM players WHERE pvid=88", 0)
	if err := (&ErasureWorker{store: s}).erase(ctx, map[string]string{"type": "player.erasure_requested.v1", "pvid": "82"}); err != nil {
		t.Fatal(err)
	}
	count("SELECT count(*) FROM fuel_help WHERE helper=82", 0)
	call(88, help, 2001)
	r = call(88, "/guild/GetFuelRequests", 1)
	if r.Data.(Object)["fuel_requests"].([]Object)[0]["supports"] != 5 {
		t.Fatal("lost completed support after helper deletion")
	}
	count("SELECT json_extract(CAST(state AS TEXT),'$.AP') FROM players WHERE pvid=81", 110)
	call(81, "/guild/Leave", 1)
	check(uri, 4, 404)
	old := owner
	owner = join(81, 11)
	if owner == old || owner == helper {
		t.Fatal("reused membership")
	}
	request()
	job.Payload["membership"] = owner.ID
	request()
	count("SELECT count(*) FROM fuel_requests WHERE guild<>0", 0)
	var body []byte
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !bytes.Contains(b, []byte(old.ID)) || !bytes.Contains(b, []byte("guild.expel.v1")) {
			t.Error("wrong event")
		}
		if body == nil {
			body = b
			w.WriteHeader(503)
			return
		}
		if !bytes.Equal(b, body) {
			t.Error("different retry body")
		}
	}))
	defer mock.Close()
	worker := ErasureWorker{s, mock.Client(), mock.URL + "/"}
	if worker.sendGuild(ctx, "4") == nil {
		t.Fatal("lost event")
	}
	now = now.Add(time.Second)
	if e = worker.sendGuild(ctx, "4"); e != nil {
		t.Fatal(e)
	}
	count("SELECT count(*) FROM guild_outbox", 0)
	now = now.Add(24 * time.Hour)
	job.Scheduled = now.UnixMilli()
	job.Expires = now.Add(time.Minute).UnixMilli()
	request()
	count("SELECT count(*) FROM fuel_requests WHERE guild=11", 1)
	if e := worker.erase(ctx, map[string]string{"type": "player.erasure_requested.v1", "pvid": "81"}); e != nil {
		t.Fatal(e)
	}
	count("SELECT count(*) FROM guild_outbox", 0)
	count("SELECT count(*) FROM fuel_requests", 0)
	check(uri, 4, 404)
}

func TestLiveGuildCharterIsolation(t *testing.T) {
	m := Membership{ID: 13, Joined: 1}
	a := Player{PVID: 14, Guild: m, InstanceNamespace: "a"}
	b := Player{PVID: 15, Guild: m, InstanceNamespace: "b"}
	if a.chatMembership().Guild == b.chatMembership().Guild {
		t.Fatal("shared private room")
	}
}
