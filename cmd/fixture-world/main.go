// SPDX-License-Identifier: GPL-3.0-only
// Command fixture-world serves a private Transport backend and HTTP game content.
package main

import (
	"blustone-game-server/internal/content"
	"blustone-game-server/internal/diagnostics"
	"blustone-game-server/internal/world"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) > 1 && os.Args[1] == "health" {
		c := http.Client{Timeout: 3 * time.Second}
		r, e := c.Get("http://127.0.0.1:8100/healthz")
		if e != nil {
			os.Exit(1)
		}
		r.Body.Close()
		if r.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	store, err := world.Open("/data/world.db", time.Now)
	if err != nil {
		log.Error("world_store_unavailable")
		os.Exit(1)
	}
	defer store.Close()
	var pv *world.Integration
	var validate world.Validate
	if os.Getenv("WORLD_PV_ORIGIN") != "" {
		pv, err = world.NewIntegration(store, "/certs")
		if err != nil {
			log.Error("invalid_world_integration")
			os.Exit(1)
		}
		validate = pv.Validate
		if err = store.EnableFightClub(os.Getenv("WORLD_CLUB_CARRY_PERCENT"), os.Getenv("WORLD_CLUB_SOCKET")); err != nil {
			log.Error("invalid_fight_club_config")
			os.Exit(1)
		}
		go store.ReportRanking()
		if err = store.TickFightClub(context.Background()); err != nil {
			log.Error("fight_club_startup_failed", "error", err)
			os.Exit(1)
		}
		go func() {
			for {
				now := time.Now().UTC()
				next := now.AddDate(0, 0, 7-(int(now.Weekday())+6)%7).Truncate(24 * time.Hour)
				time.Sleep(time.Until(next))
				if e := store.TickFightClub(context.Background()); e != nil {
					log.Error("fight_club_rollover_failed", "error", e)
				}
			}
		}()
	} else {
		display, err := store.ListenDisplay("/data/display")
		if err != nil {
			log.Error("display_unavailable", "reason", err)
			os.Exit(1)
		}
		defer display.Close()
		validate, err = world.Validator("/certs")
		if err != nil {
			log.Error("world_identity_unavailable")
			os.Exit(1)
		}
	}
	chat := os.Getenv("WORLD_GAME_CHAT_IDENTITY") != ""
	if chat && (pv == nil || os.Getenv("WORLD_QUEUE_ORIGIN") == "" || os.Getenv("WORLD_QUEUE_ID") != os.Getenv("WORLD_ID")) {
		log.Error("invalid_guild_chat_configuration")
		os.Exit(1)
	}
	tracking := os.Getenv("WORLD_GAMEPLAY_ENABLED")
	if tracking != "" && tracking != "0" && (tracking != "1" || os.Getenv("WORLD_QUEUE_ORIGIN") == "" || os.Getenv("WORLD_QUEUE_ID") != os.Getenv("WORLD_ID") || pv == nil) {
		log.Error("invalid_statistics_configuration")
		os.Exit(1)
	}
	supplies := os.Getenv("WORLD_SUPPLIES_ENABLED")
	if supplies != "" && supplies != "0" && (supplies != "1" || os.Getenv("WORLD_QUEUE_ORIGIN") == "" || os.Getenv("WORLD_QUEUE_ID") != os.Getenv("WORLD_ID") || pv == nil) {
		log.Error("invalid_supplies_configuration")
		os.Exit(1)
	}
	if err := store.ConfigureSupplyTiming(os.Getenv("WORLD_SUPPLY_CLAIM_LIFETIME"), os.Getenv("WORLD_SUPPLY_CLEANUP_INTERVAL")); err != nil {
		log.Error("invalid_supply_timing")
		os.Exit(1)
	}
	store.SuppliesEnabled = supplies == "1"
	reset := os.Getenv("WORLD_RESET_ENABLED")
	if reset != "" && reset != "0" && (reset != "1" || pv == nil || os.Getenv("WORLD_QUEUE_ORIGIN") == "") {
		log.Error("invalid_world_reset_configuration")
		os.Exit(1)
	}
	if os.Getenv("WORLD_EXPORT_PV_ORIGIN") != "" && os.Getenv("WORLD_QUEUE_ORIGIN") == "" {
		log.Error("world_export_requires_queue")
		os.Exit(1)
	}
	game := &world.Server{Store: store, Validate: validate, Log: log}
	if err = game.ConfigureFightEvent(os.Getenv("FIGHT_ACCOUNT_ORIGIN"), os.Getenv("FIGHT_BANNER_IMAGE"), os.Getenv("FIGHT_EVENT_ICON"), os.Getenv("FIGHT_EVENT_START"), os.Getenv("FIGHT_EVENT_END")); err != nil || os.Getenv("FIGHT_ACCOUNT_ORIGIN") != "" && (tracking != "1" || supplies != "1") {
		log.Error("invalid_fight_event_configuration")
		os.Exit(1)
	}
	if err = game.SetBlitzMode(os.Getenv("WORLD_BLITZ_MODE")); err != nil {
		log.Error("invalid_blitz_mode", "reason", err)
		os.Exit(1)
	}
	if err = game.Load("/contracts.json", "/reference"); err != nil {
		log.Error("reference_load_failed", "reason", err)
		os.Exit(1)
	}
	if origin := os.Getenv("WORLD_QUEUE_ORIGIN"); origin != "" {
		worker, err := world.NewErasureWorker(store, origin, os.Getenv("WORLD_QUEUE_ID"), os.Getenv("WORLD_QUEUE_CERT_DIR"))
		if err != nil {
			log.Error("invalid_world_queue_configuration")
			os.Exit(1)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if tracking == "1" {
			worker.StartGameplay(ctx, log, os.Getenv("WORLD_ID"))
		}
		if chat {
			if err := worker.StartGuildChat(ctx, log, os.Getenv("WORLD_ID"), os.Getenv("WORLD_GUILD_FUEL_PER_HELP")); err != nil {
				log.Error("guild_chat_start_failed")
				os.Exit(1)
			}
		}
		go worker.Run(ctx, log)
		if store.SuppliesEnabled {
			go worker.RunSupplies(ctx, log, pv)
		}
		if reset == "1" {
			resets, err := worker.Resetter(os.Getenv("WORLD_ID"))
			if err != nil {
				log.Error("invalid_world_reset_configuration")
				os.Exit(1)
			}
			go resets.Run(ctx, log)
		}
		if pv := os.Getenv("WORLD_EXPORT_PV_ORIGIN"); pv != "" {
			export, err := worker.Exporter(pv, os.Getenv("WORLD_EXPORT_PV_CERT_DIR"))
			if err != nil {
				log.Error("invalid_world_export_configuration")
				os.Exit(1)
			}
			go export.Run(ctx, log)
		}
	}
	mux := http.NewServeMux()
	content.RegisterManifest(mux)
	mux.Handle("GET /profiles/", http.StripPrefix("/profiles/", http.FileServer(http.Dir("/profiles"))))
	world.RegisterEvents(mux, log, "/reference")
	content.RegisterVillage(mux, log, "/reference")
	mux.HandleFunc("GET /maintenance", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><title>Fixture World</title><h1>Local fixture world under construction</h1>"))
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	if pv != nil {
		mux.HandleFunc("GET /readyz", pv.Ready)
		private := http.Server{Addr: ":9443", Handler: diagnostics.Observe(log, "private", pv.Handler(game)), TLSConfig: pv.TLS, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
		go func() {
			if err := private.ListenAndServeTLS("", ""); err != nil {
				log.Error("private_listener_failed")
				os.Exit(1)
			}
		}()
	} else {
		mux.HandleFunc("GET /readyz", readiness)
		mux.Handle("/", game)
		// Only the isolated Transport lab uses the echo probe.
		mux.HandleFunc("POST /demo/echo", func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
			if r.ParseForm() != nil {
				http.Error(w, "invalid form", 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"result_code": 1, "ret_data": map[string]string{"message": r.PostForm.Get("message"), "backend": "synthetic-demo"}})
		})
	}
	// The integrated profile accepts decoded forms only on the mTLS listener.
	server := http.Server{Addr: ":8100", Handler: diagnostics.Observe(log, "http", mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Info("fixture_world_started", "integrated", pv != nil)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("server_stopped", "error", err)
		os.Exit(1)
	}
}
