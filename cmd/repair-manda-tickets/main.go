// SPDX-License-Identifier: GPL-3.0-only
// Offline, one-time conversion of legacy Manda shop ticket stacks.
package main

import (
	"blustone-game-server/internal/world"
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

func main() {
	path := flag.String("db", "", "existing offline world database")
	expected := flag.Int("apply-count", -1, "commit only if this many tickets match; omit to preview")
	flag.Parse()
	if *path == "" || flag.NArg() != 0 || *expected < -1 {
		flag.Usage()
		os.Exit(2)
	}
	abs, err := filepath.Abs(*path)
	if err != nil {
		log.Fatal(err)
	}
	if info, err := os.Stat(abs); err != nil || !info.Mode().IsRegular() {
		log.Fatal("expected an existing database file")
	}
	mode, status := "ro", "preview"
	if *expected >= 0 {
		mode, status = "rw", "committed"
	}
	file := url.URL{Scheme: "file", Path: filepath.ToSlash(abs), RawQuery: "mode=" + mode}
	db, err := sql.Open("sqlite", file.String())
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	players, tickets, err := world.RepairMandaTickets(context.Background(), db, *expected, time.Now())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s players=%d tickets=%d\n", status, players, tickets)
}
