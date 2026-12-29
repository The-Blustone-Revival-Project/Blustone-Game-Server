// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"blustone-game-server/internal/mailgrant"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Integration keeps the private PV callback listener separate from the
// Transport backend. Only the readiness response is available without mTLS.
type Integration struct {
	chatIdentity     string
	transport        string
	store            *Store
	world            int32
	origin, identity string
	client           *http.Client
	admit            bool
	npcProfiles      bool
	TLS              *tls.Config
}

func absolute(raw, scheme string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == scheme && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func NewIntegration(s *Store, dir string) (*Integration, error) {
	transport := os.Getenv("WORLD_TRANSPORT_IDENTITY")
	chat := os.Getenv("WORLD_GAME_CHAT_IDENTITY")
	if chat != "" && (!absolute(chat, "spiffe") || chat == transport || chat == os.Getenv("WORLD_PV_IDENTITY")) {
		return nil, unavailable
	}
	if !absolute(transport, "spiffe") || transport == os.Getenv("WORLD_PV_IDENTITY") {
		return nil, unavailable
	}
	raw := os.Getenv("WORLD_ID")
	id, e := strconv.ParseInt(raw, 10, 32)
	origin := strings.TrimRight(os.Getenv("WORLD_PV_ORIGIN"), "/")
	identity := os.Getenv("WORLD_PV_IDENTITY")
	assets := strings.TrimRight(os.Getenv("WORLD_ASSET_ORIGIN"), "/")
	photo := os.Getenv("WORLD_PROFILE_URL")
	if e != nil || id <= 0 || raw != strconv.FormatInt(id, 10) || !absolute(origin, "https") || !absolute(identity, "spiffe") || !absolute(assets, "http") || !absolute(photo, "http") {
		return nil, unavailable
	}
	if q := os.Getenv("WORLD_QUEUE_ID"); q != "" && q != raw {
		return nil, unavailable
	}
	client, e := worldClient(dir)
	if e != nil {
		return nil, e
	}
	pair, e := tls.LoadX509KeyPair(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key"))
	if e != nil {
		return nil, e
	}
	pem, e := os.ReadFile(filepath.Join(dir, "client-ca.crt"))
	ca := x509.NewCertPool()
	if e != nil || !ca.AppendCertsFromPEM(pem) {
		return nil, unavailable
	}
	eventRoot = assets + "/resources/events/v2/"
	defaultPhoto = photo
	return &Integration{
		store: s, world: int32(id), origin: origin, client: client,
		transport: transport, identity: identity, chatIdentity: chat,
		admit:       os.Getenv("WORLD_ADMIT_PLAYERS") == "true",
		npcProfiles: os.Getenv("WORLD_NPC_PROFILES") == "true",
		TLS:         callbackTLS(pair, ca),
	}, nil
}

func callbackTLS(pair tls.Certificate, ca *x509.CertPool) *tls.Config {
	// PV probes without a client certificate. Each POST handler additionally
	// checks a verified chain and its own pinned caller URI.
	return &tls.Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.SecP384r1MLKEM1024}, Certificates: []tls.Certificate{pair}, ClientCAs: ca, ClientAuth: tls.VerifyClientCertIfGiven}
}

var invalidLogin = errors.New("invalid player credential")

func (i *Integration) post(ctx context.Context, path string, in, out any) error {
	b, e := json.Marshal(in)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", i.origin+"/internal/accounts/v1/"+path, bytes.NewReader(b))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	r, e := i.client.Do(req)
	if e != nil {
		return unavailable
	}
	defer r.Body.Close()
	if r.StatusCode == 401 {
		return invalidLogin
	}
	b, e = io.ReadAll(io.LimitReader(r.Body, 65537))
	if e != nil || r.StatusCode != 200 || len(b) > 65536 || json.Unmarshal(b, out) != nil {
		return unavailable
	}
	return nil
}

type veteranCreditSource struct{}
type requestedProfiles struct{}

func (i *Integration) Validate(ctx context.Context, id uint32, otp string) (Identity, error) {
	// The local guest lab has its own contract. This is PV's integrated path.
	contacts := ctx.Value(privateContacts{}) == true
	in := Object{"pvid": id, "omit_friends": !contacts}
	profiles, _ := ctx.Value(requestedProfiles{}).([]uint32)
	if len(profiles) > 0 {
		in["profile_ids"] = profiles
	}
	if otp != "" {
		in["otp"] = otp
	} else {
		alias := equipmentBinding(ctx)
		if alias == "" {
			return Identity{}, nil
		}
		in["session"], in["operation"] = alias, equipmentPromotion
	}
	var who struct {
		Valid   bool   `json:"valid"`
		PVID    uint32 `json:"pvid"`
		Name    string `json:"display_name"`
		Profile string `json:"profile_url"`
		Context struct {
			Clock     *activityClock    `json:"activity_clock"`
			Country   string            `json:"country_code"`
			World     int32             `json:"world_id"`
			PVID      uint32            `json:"pvid"`
			VIP       *uint32           `json:"vip_exp"`
			Profiles  map[uint32]uint32 `json:"profile_vip"`
			Synthetic []uint32          `json:"synthetic_profiles"`
			Friends   map[uint32]uint32 `json:"friend_vip"`
		} `json:"world_context"`
	}
	if e := i.post(ctx, "resolve-player-context", in, &who); e == invalidLogin {
		return Identity{}, nil
	} else if e != nil || !who.Valid || who.PVID != id {
		return Identity{}, unavailable
	}
	data := who.Context
	if data.World != i.world || data.PVID != id || data.VIP == nil || (contacts && data.Friends == nil) {
		return Identity{}, unavailable
	}
	out := Identity{Clock: data.Clock, Country: data.Country, Valid: true, PVID: id, Name: who.Name, Profile: who.Profile, VIP: data.VIP, PeerVIP: data.Friends, NPCProfiles: i.npcProfiles}
	if source := ctx.Value(veteranCreditSource{}); otp != "" && (source == "login" || source == "goals") {
		out.creditVeteran = func(ctx context.Context, now int64) (Object, error) {
			// Bound the second PV call while a claim is staged in SQLite.
			// A timeout rolls back the items. Retrying cannot double-credit XP.
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			var receipt struct {
				Previous *uint32 `json:"prev"`
				Current  *uint32 `json:"cur"`
			}
			request := Object{"pvid": id, "otp": otp, "reward_day": time.Unix((Calendar{Clock: data.Clock}).rewardDay(now)*daySeconds, 0).UTC().Format(time.DateOnly)}
			if source == "goals" {
				request["source"] = "goals"
			}
			err := i.post(ctx, "daily-veteran", request, &receipt)
			if err != nil {
				return nil, err
			}
			if receipt.Current == nil || receipt.Previous == nil || *receipt.Previous > *receipt.Current {
				return nil, unavailable
			}
			return pair(int(*receipt.Previous), int(*receipt.Current)), nil
		}
	}
	for peer := range data.Friends {
		out.Friends = append(out.Friends, peer)
	}
	slices.Sort(out.Friends)
	// A public profile must never qualify as a friend for assistance or battle.
	if len(profiles) > 0 {
		if data.Profiles == nil || data.Synthetic == nil {
			return Identity{}, unavailable
		}
		out.PeerVIP = data.Profiles
		out.AllowedNPC = data.Synthetic
	}
	return out, nil
}

type playerReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func saved(ctx context.Context, db playerReader, id uint32) (*Player, error) {
	var raw []byte
	e := db.QueryRowContext(ctx, "SELECT state FROM players WHERE pvid=?", id).Scan(&raw)
	if e != nil {
		return nil, e
	}
	var p Player
	if json.Unmarshal(raw, &p) != nil || !p.valid(id) {
		return nil, unavailable
	}
	return &p, nil
}

// Load approved peers before apply takes SQLite's sole connection.
func (s *Store) loadPeers(ctx context.Context, who *Identity, path, list string) error {
	who.Peers = map[uint32]*Player{}
	var requested []uint32
	if path == "/world/GetUserDetail" && (len(list) > 32768 || json.Unmarshal([]byte(list), &requested) != nil || len(requested) > 50) {
		return nil
	}
	for id := range who.PeerVIP {
		if path == "/world/GetUserDetail" && !slices.Contains(requested, id) {
			continue
		}
		if err := s.loadPeer(ctx, who, id, path == "/world/GetUserDetail"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) loadPeer(ctx context.Context, who *Identity, id uint32, requireLeader bool) error {
	vip, approved := who.PeerVIP[id]
	if !approved {
		return nil
	}
	p, err := saved(ctx, s.db, id)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	p.initSkills(s.skillRules)
	if requireLeader && !p.hasRepresentative() {
		return nil
	}
	if who.Peers == nil {
		who.Peers = make(map[uint32]*Player)
	}
	p.Supply.PlatformVIP = &vip
	who.Peers[id] = p
	return nil
}

func (i *Integration) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	var data struct {
		World             int32 `json:"world_id"`
		ValidationVersion int   `json:"validation_version"`
	}
	ok := i.admit && i.store.db.PingContext(ctx) == nil && i.post(ctx, "world-ready", Object{}, &data) == nil && data.World == i.world && data.ValidationVersion == 3
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if !ok {
		w.WriteHeader(503)
	}
	_ = json.NewEncoder(w).Encode(Object{"gameplay_ready": ok})
}

func (i *Integration) Handler(game http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", i.Ready)
	mux.HandleFunc("POST /internal/world/v1/guild-membership", i.guildMembership)
	mux.Handle("POST /internal/mail/v1/grants", mailgrant.Receiver{DB: i.store.db, World: i.world, PVIdentity: i.identity, Credit: credit})
	mux.HandleFunc("POST /internal/world/v1/summary", i.summary)
	if game != nil {
		mux.HandleFunc("POST /", func(w http.ResponseWriter, r *http.Request) {
			if !trusted(r, i.transport) {
				w.WriteHeader(403)
				return
			}
			game.ServeHTTP(w, withEquipmentBinding(r))
		})
	}
	return mux
}

func trusted(r *http.Request, uri string) bool {
	return uri != "" && r.TLS != nil && len(r.TLS.VerifiedChains) > 0 && len(r.TLS.PeerCertificates) > 0 && len(r.TLS.PeerCertificates[0].URIs) == 1 && r.TLS.PeerCertificates[0].URIs[0].String() == uri
}

func (p *Player) hasRepresentative() bool {
	c := p.card(p.Leader)
	return c != nil && c.Ref != ""
}

// A reset removes the save, but PV intentionally retains world visit history.
// Check a single bounded batch without creating saves or returning save data.
func (i *Integration) visitors(w http.ResponseWriter, r *http.Request, ids []uint32) {
	if len(ids) == 0 || len(ids) > 100 || slices.Contains(ids, 0) {
		w.WriteHeader(400)
		return
	}
	raw, _ := json.Marshal(ids)
	rows, err := i.store.db.QueryContext(r.Context(), "SELECT pvid,state FROM players WHERE pvid IN (SELECT value FROM json_each(?))", string(raw))
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer rows.Close()
	eligible := []uint32{}
	for rows.Next() {
		var id uint32
		var state []byte
		var p Player
		if rows.Scan(&id, &state) != nil {
			w.WriteHeader(503)
			return
		}
		if json.Unmarshal(state, &p) == nil && p.valid(id) && p.hasRepresentative() {
			eligible = append(eligible, id)
		}
	}
	if rows.Err() != nil {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(Object{"world_id": i.world, "eligible_ids": eligible})
}

func (i *Integration) summary(w http.ResponseWriter, r *http.Request) {
	if !trusted(r, i.identity) {
		w.WriteHeader(403)
		return
	}
	var in struct {
		World         int32    `json:"world_id"`
		PVID          uint32   `json:"pvid"`
		Candidates    []uint32 `json:"candidate_ids"`
		SupplyPreview bool     `json:"supply_preview"`
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if e != nil || json.Unmarshal(raw, &in) != nil || in.World != i.world || (!in.SupplyPreview && (in.PVID == 0) == (in.Candidates == nil)) {
		w.WriteHeader(400)
		return
	}
	if in.SupplyPreview {
		if !i.store.SuppliesEnabled || in.Candidates != nil {
			w.WriteHeader(409)
			return
		}
		var exists bool
		if in.PVID != 0 {
			if err := i.store.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM players WHERE pvid=?)", in.PVID).Scan(&exists); err != nil {
				w.WriteHeader(503)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(Object{"world_id": i.world, "enabled": true, "claim_seconds": i.store.supplyLifetime, "exists": exists, "items": i.store.supplyItems})
		return
	}
	if in.Candidates != nil {
		i.visitors(w, r, in.Candidates)
		return
	}
	p, e := saved(r.Context(), i.store.db, in.PVID)
	out := Object{"world_id": i.world, "pvid": in.PVID, "exists": false, "free_manda": 0, "area10": false}
	if e == nil {
		out["exists"] = true
		out["free_manda"] = p.Free
		out["area10"] = p.Stars[stageID(10)] > 0
	} else if e != sql.ErrNoRows {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// The receipt and inventory update commit together. Never create a save
// for a late delivery or silently substitute an unknown reward.
func credit(ctx context.Context, tx *sql.Tx, id uint32, items []mailgrant.Item) error {
	p, e := saved(ctx, tx, id)
	if e != nil {
		return e
	}
	for _, item := range items {
		if item.Quantity == 0 || item.Quantity > math.MaxInt32 {
			return unavailable
		}
		// FMD1 is the same free, world-scoped currency as stage rewards.
		// The receiver commits this credit with its unique grant receipt.
		if item.Code == "FMD1" {
			if p.Free > math.MaxInt32-int(item.Quantity) {
				return unavailable
			}
			p.Free += int(item.Quantity)
			continue
		}
		if item.Code != "local_ap_coupon" {
			return unavailable
		}
		for _, stack := range p.Items {
			if stack.Ref == item.Code && stack.Qty > math.MaxInt32-int(item.Quantity) {
				return unavailable
			}
		}
		p.grantStack(item.Code, int(item.Quantity))
	}
	if !p.valid(id) {
		return unavailable
	}
	p.ensureNamespace()
	raw, e := json.Marshal(p)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "UPDATE players SET state=? WHERE pvid=?", raw, id)
	return e
}
