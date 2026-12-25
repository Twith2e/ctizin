// Command import loads the research sheets in data/sheets into Postgres.
//
//	go run ./cmd/import -dry-run     # check the sheets, save nothing
//	go run ./cmd/import              # import
package main

import (
	"civora/internal/config"
	"civora/internal/database"
	"civora/internal/importer"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	dir := flag.String("dir", "data/sheets", "folder holding the CSV sheets")
	dry := flag.Bool("dry-run", false, "run everything, then roll back")
	reason := flag.String("reason", "", "recorded in data_revisions (default: sheet import and the time)")
	flag.Parse()

	if err := godotenv.Load(); err != nil {
		log.Println(".env file not found (using system environment)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cfg := config.LoadConfig()
	db, err := database.NewPostgresDB(ctx, cfg.ConnStr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot connect to the database:", err)
		os.Exit(1)
	}
	defer db.Close()

	err = importer.Run(ctx, db, importer.Options{Dir: *dir, Reason: *reason, DryRun: *dry, Out: os.Stdout})
	if err != nil {
		if !errors.Is(err, importer.ErrInvalidSheets) {
			fmt.Fprintln(os.Stderr, "import failed:", err)
		}
		os.Exit(1)
	}
}
