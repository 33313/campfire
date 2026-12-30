package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/33313/campfire/internal/api"
	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/config"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/mcp"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/stream"
	"github.com/33313/campfire/internal/updates"
	"github.com/33313/campfire/internal/web"
)

var version string

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

var errRestored = errors.New("reopen after restore")
var errRestart = errors.New("restart")

func main() {
	log.SetFlags(log.Ltime)
	err := run(os.Args[1:])
	if errors.Is(err, errRestart) {
		log.Print("restarting")
		err = restart()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "campfire:", err)
		os.Exit(1)
	}
}

func usage() string {
	return `campfire — a self-hosted kanban work tracker

usage:
  campfire [serve]              run the server (default)
  campfire init                 write a configuration file with every setting in it
  campfire snapshot             take a snapshot now and exit
  campfire restore <snapshot>   restore records and media from a snapshot
  campfire restore -allow-missing-media <snapshot>   recover with missing or damaged media
  campfire restore -at <time>   rebuild the database as it was at a moment, from
                                snapshots.replica ("latest" for the newest)
  campfire check                verify the database's integrity and exit
  campfire reset-account <username>   for someone locked out: set a new password,
                                print it, and turn 2FA off
  campfire version              print the version and exit

flags, before or after the command:
  -data <dir>     data directory: the configuration file, database and snapshots
                   (default: the operating system's data directory)
  -config <path>   configuration file (default: campfire.json in the data directory)
  -version         print the version and exit
`
}

func run(args []string) error {
	fs := flag.NewFlagSet("campfire", flag.ContinueOnError)
	dataDir := fs.String("data", config.DataDir(), "data directory")
	configPath := fs.String("config", "", "configuration file")
	showVersion := fs.Bool("version", false, "print the version and exit")
	at := fs.String("at", "", "restore: the moment to restore to")
	partial := fs.Bool("allow-missing-media", false, "restore a snapshot with missing or damaged media")
	fs.SetOutput(io.Discard)
	rest, err := parseFlagsAnywhere(fs, args)
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		return fmt.Errorf("%w\n\n%s", err, usage())
	}
	command := "serve"
	if len(rest) > 0 {
		command, rest = rest[0], rest[1:]
	}
	if errors.Is(err, flag.ErrHelp) || command == "help" {
		fmt.Print(usage())
		return nil
	}

	if command == "version" || *showVersion {
		if err := requireNoArgs("version", rest); err != nil {
			return err
		}
		fmt.Println(buildVersion())
		return nil
	}

	if *at != "" && command != "restore" {
		return fmt.Errorf("-at is for restore, not %s", command)
	}
	if *partial && (command != "restore" || *at != "") {
		return errors.New("-allow-missing-media requires a snapshot restore")
	}

	dir, err := filepath.Abs(*dataDir)
	if err != nil {
		return err
	}
	if *configPath == "" {
		*configPath = config.Path(dir)
	} else if _, err := os.Stat(*configPath); errors.Is(err, os.ErrNotExist) && command != "init" {
		return fmt.Errorf("the configuration file %s does not exist; check -config, or write one with campfire init", *configPath)
	}
	cfg, err := config.Load(*configPath, dir)
	if err != nil {
		return err
	}

	switch command {
	case "init":
		if err := requireNoArgs(command, rest); err != nil {
			return err
		}
		if err := cfg.Write(*configPath); err != nil {
			return err
		}
		fmt.Println("wrote", *configPath)
		return nil
	case "restore":
		if *at != "" {
			if err := requireNoArgs("restore -at", rest); err != nil {
				return err
			}
			return restoreAt(cfg, *at)
		}
		if len(rest) != 1 {
			return errors.New("restore needs the path of a snapshot, or -at and a moment")
		}
		return restore(cfg, rest[0], *partial)
	case "snapshot":
		if err := requireNoArgs(command, rest); err != nil {
			return err
		}
		return snapshotOnce(cfg)
	case "check":
		if err := requireNoArgs(command, rest); err != nil {
			return err
		}
		return check(cfg)
	case "reset-account":
		if len(rest) != 1 {
			return errors.New("reset-account needs one username")
		}
		return resetAccount(cfg, rest[0])
	case "serve":
		if err := requireNoArgs(command, rest); err != nil {
			return err
		}
		var last api.RestoreResult
		for {
			change, err := startServer(cfg, *configPath, &last)
			if err != nil || change == nil {
				return err
			}
			if err = change(); err != errRestored {
				return err
			}
		}
	}
	return fmt.Errorf("unknown command %q\n\n%s", command, usage())
}

func parseFlagsAnywhere(fs *flag.FlagSet, args []string) (rest []string, err error) {
	for {
		if err := fs.Parse(args); err != nil {
			return rest, err
		}
		parsed := len(args) - fs.NArg()
		if fs.NArg() == 0 || parsed > 0 && args[parsed-1] == "--" {
			return append(rest, fs.Args()...), nil
		}
		rest, args = append(rest, fs.Arg(0)), fs.Args()[1:]
	}
}

func requireNoArgs(command string, rest []string) error {
	if len(rest) > 0 {
		return fmt.Errorf("%s takes no arguments, got %q\n\n%s", command, rest[0], usage())
	}
	return nil
}

func misplacedDatabase(path string) string {
	cut := strings.IndexAny(path, "#?")
	if cut < 0 {
		return ""
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if v, err := store.FileVersion(path[:cut]); err != nil || v == 0 {
		return ""
	}
	return path[:cut]
}

func open(cfg config.Config) (*store.DB, error) {
	if old := misplacedDatabase(cfg.Database); old != "" {
		return nil, fmt.Errorf("versions up to 1.10.0 kept this database in %s, because its path contains # or ?\n\n"+
			"stop Campfire, move %s to %s, move %s-wal to %s-wal if it exists, then start again",
			old, old, cfg.Database, old, cfg.Database)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Database), 0o700); err != nil {
		return nil, err
	}
	db, err := store.OpenMigrating(cfg.Database, func(db *store.DB, from int) error {
		snap, err := backup.TakeBeforeMigration(context.Background(), db, cfg.Snapshots.Dir)
		if err != nil {
			return err
		}
		log.Printf("migrating %s from schema version %d to %d; to go back, restore %s with the older binary",
			db.Path, from, store.Version(), snap.Path)
		return nil
	})
	if errors.Is(err, store.ErrTooNew) {
		return nil, withDowngradeAdvice(cfg, err)
	}
	if err != nil {
		return nil, withRecoveryAdvice(cfg, err)
	}
	return db, nil
}

func withDowngradeAdvice(cfg config.Config, err error) error {
	snap := backup.BeforeMigration(cfg.Snapshots.Dir, store.Version())
	if snap == "" {
		return fmt.Errorf("%w\n\nrun the newer binary; no snapshot from before the migration was found in %s", err, cfg.Snapshots.Dir)
	}
	return fmt.Errorf("%w\n\nrun the newer binary, or go back to %s, taken before the migration, losing what changed since:  campfire restore %s",
		err, snap, snap)
}

func check(cfg config.Config) error {
	db, err := open(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.CheckIntegrity(context.Background()); err != nil {
		return withRecoveryAdvice(cfg, err)
	}
	fmt.Println("ok:", cfg.Database)
	return nil
}

func resetAccount(cfg config.Config, username string) error {
	if _, err := os.Stat(cfg.Database); err != nil {
		return fmt.Errorf("%w; use the same -data or -config as the server", err)
	}
	if v, err := store.FileVersion(cfg.Database); err == nil && v < store.Version() {
		return fmt.Errorf("%s was written by an older version; start this version of the server once to update it, then try again", cfg.Database)
	}
	db, err := open(cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	u, password, err := core.New(db).ResetAccount(context.Background(), username)
	if refused, ok := errors.AsType[*core.Error](err); ok {
		return errors.New(refused.Message)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "reset %s: 2FA is off, and browser sessions and reset links have ended.\n"+
		"Sign in with this password, then change it under Account:\n", u.Username)
	fmt.Println(password)
	return nil
}

func startServer(cfg config.Config, configPath string, last *api.RestoreResult) (func() error, error) {
	db, err := open(cfg)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		db.Close()
		return nil, err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return serve(ctx, cfg, configPath, db, listener, newRestarts(last))
}

type unusedConns struct {
	mu   sync.Mutex
	open map[net.Conn]bool
}

func (u *unusedConns) track(conn net.Conn, state http.ConnState) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if state == http.StateNew {
		u.open[conn] = true
	} else {
		delete(u.open, conn)
	}
}

func (u *unusedConns) close() {
	u.mu.Lock()
	defer u.mu.Unlock()
	for conn := range u.open {
		conn.Close()
	}
}

func serve(parent context.Context, cfg config.Config, configPath string, db *store.DB, listener net.Listener, changes *restarts) (func() error, error) {
	defer listener.Close()
	defer db.Close()

	svc := core.New(db)
	bus := stream.NewBus()
	apiServer := api.New(svc, bus)
	client := web.Handler()
	client.Colors = apiServer.PageColors
	var tabMu sync.Mutex
	setTab := func() {
		tabMu.Lock()
		defer tabMu.Unlock()
		ap, err := svc.Appearance(context.Background())
		if err != nil {
			log.Printf("reading the tab title and icon: %v", err)
			return
		}
		client.SetTab(web.Tab{Title: ap.Title, Icon: ap.Icon})
	}
	setTab()
	svc.Notify = func(e store.Event) {
		apiServer.Publish(e)
		if e.Kind == store.EvInstance {
			setTab()
		}
	}

	mux := http.NewServeMux()
	apiServer.HiddenTabGrace, _ = cfg.HiddenTabGrace()
	apiServer.MaxImage = cfg.Images.MaxMB << 20
	apiServer.MaxVideo = cfg.Videos.MaxMB << 20
	apiServer.Snapshots = api.Snapshots{Snapshots: cfg.Snapshots,
		Take: func(ctx context.Context) (backup.Snapshot, error) { return takeSnapshot(ctx, cfg, db) }}
	apiServer.Updates = updates.New(buildVersion())
	apiServer.Snapshots.LastRestore = *changes.last
	apiServer.Snapshots.Restore = func(ctx context.Context, a core.Actor, path string, missing []int64, id string) error {
		return changes.restore(ctx, cfg, a, path, missing, id)
	}
	exe, updateErr := updates.Executable(buildVersion())
	svc.AutomaticUpdatesDefault = cfg.Updates.Automatic
	if cfg.Updates.Automatic {
		log.Print("updates.automatic is deprecated: it applies until automatic updates are set in Administration → Instance, then delete it")
	}
	if updateErr != nil {
		apiServer.UpdateUnavailable = updateErr.Error()
	} else {
		apiServer.InstallUpdate = func(ctx context.Context, a core.Actor) error {
			return changes.update(ctx, exe, apiServer.Updates, func(version string) error {
				return svc.RecordInstance(ctx, a, "update", buildVersion(), version)
			})
		}
	}
	apiServer.Data = api.Data{Database: cfg.Database, Config: configPath, Snapshots: cfg.Snapshots.Dir,
		MovesSnapshots: movesSnapshots(cfg),
		Fixed:          os.Getenv("CAMPFIRE_CONTAINER") != "",
		Move: func(ctx context.Context, a core.Actor, dir string) error {
			return changes.move(cfg, configPath, dir, func() error {
				return svc.RecordInstance(ctx, a, "data_directory", filepath.Dir(cfg.Database), filepath.Clean(dir))
			})
		}}
	mux.Handle("/api/", apiServer)
	if cfg.MCP.Enabled {
		mux.Handle("/mcp", mcp.New(svc, buildVersion()))
		log.Print("agent interface (MCP) on /mcp, authenticated by access token")
	} else {
		log.Print("agent interface (MCP) is off; enable it in the configuration file")
	}
	webRoutes := http.NewServeMux()
	webRoutes.Handle("GET /{identifier}/media/{filename}", apiServer)
	webRoutes.Handle("/", client)
	mux.Handle("/", webRoutes)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           web.Secure(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	unused := unusedConns{open: map[net.Conn]bool{}}
	srv.ConnState = unused.track
	srv.RegisterOnShutdown(unused.close)

	stopSnapshots := startSnapshots(cfg, db, func() { apiServer.Announce("snapshots") })
	defer stopSnapshots()
	stopReplica, err := startReplica(cfg, db)
	if err != nil {
		return nil, err
	}
	defer stopReplica()
	stopChecks := startIntegrityChecks(cfg, db)
	defer stopChecks()

	ctx, cancel := context.WithCancel(parent)
	var workers sync.WaitGroup
	defer workers.Wait()
	defer cancel()
	workers.Go(func() { apiServer.CheckSnapshots(ctx) })
	workers.Go(func() { apiServer.PollForges(ctx) })
	workers.Go(func() { apiServer.PollManualPulls(ctx) })
	if cfg.Updates.Check {
		workers.Go(func() {
			apiServer.Updates.Run(ctx, func() {
				apiServer.Announce("updates")
				status := apiServer.Updates.Status()
				if !status.Newer || status.Error != "" || apiServer.InstallUpdate == nil {
					return
				}
				if on, err := svc.AutomaticUpdates(ctx); err != nil {
					log.Printf("automatic update: %v", err)
				} else if on {
					if err := apiServer.InstallUpdate(ctx, core.Actor{}); err != nil {
						log.Printf("automatic update: %v", err)
					}
				}
			})
		})
	} else {
		log.Print("update check is off")
	}

	log.Printf("campfire %s listening on http://%s (data: %s)", buildVersion(), listener.Addr(), cfg.Database)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	var change func() error
	select {
	case err := <-served:
		return nil, err
	case <-ctx.Done():
	case change = <-changes.ready:
	}
	cancel()
	bus.Close()
	shutdown, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	if srv.Shutdown(shutdown) != nil {
		srv.Close()
	}
	if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return nil, err
	}
	log.Print("stopped")
	return change, nil
}

func installAndRestart(exe, staged string) error {
	err := updates.Replace(exe, staged)
	os.Remove(staged)
	if err != nil {
		log.Printf("installing the update failed: %v", err)
		return restartAt(exe)
	}
	log.Print("restarting with the new binary")
	if err := restartAt(exe); err != nil {
		log.Printf("starting the new binary failed: %v", err)
		if restoreErr := os.Rename(exe+".previous", exe); restoreErr != nil {
			return errors.Join(err, restoreErr)
		}
		return restartAt(exe)
	}
	return nil
}

func movesSnapshots(cfg config.Config) bool {
	return cfg.Snapshots.Dir == filepath.Join(filepath.Dir(cfg.Database), "snapshots")
}

func checkMoveTarget(cfg config.Config, configPath, dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("give the full path of a directory")
	}
	dir = filepath.Clean(dir)
	if dir == filepath.Dir(cfg.Database) {
		return errors.New("the data is already there")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "campfire.db")); err == nil {
		return fmt.Errorf("%s already holds a campfire.db", dir)
	}
	probe, err := os.CreateTemp(dir, ".campfire-")
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w", dir, err)
	}
	probe.Close()
	os.Remove(probe.Name())
	if err := config.CanWrite(configPath); err != nil {
		return fmt.Errorf("cannot rewrite %s: %w", configPath, err)
	}
	return nil
}

func moveData(cfg config.Config, configPath, dir string) error {
	dir = filepath.Clean(dir)
	db, err := store.Open(cfg.Database)
	if err != nil {
		return err
	}
	defer db.Close()
	moved := cfg
	moved.Database = filepath.Join(dir, "campfire.db")
	if err := backup.CopyDatabase(context.Background(), db, moved.Database); err != nil {
		return err
	}
	if movesSnapshots(cfg) {
		moved.Snapshots.Dir = filepath.Join(dir, "snapshots")
		if err := backup.CopyAll(cfg.Snapshots.Dir, moved.Snapshots.Dir); err != nil {
			os.Remove(moved.Database)
			return err
		}
	}
	if err := moved.Write(configPath); err != nil {
		os.Remove(moved.Database)
		return err
	}
	log.Printf("moved the data to %s; the old files in %s can be deleted", dir, filepath.Dir(cfg.Database))
	return nil
}
