// Package config reads the one configuration file an instance has.
//
// A laptop and a shared server run the same application, configured the same
// way (SPEC.md §1). Every setting exists in both profiles; there are no
// editions and no profile-specific keys.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Config struct {
	// Addr is where the server listens. It binds to loopback only unless this
	// is explicitly set to something else: a binary run on a laptop must not
	// silently serve the network it is attached to (SPEC.md §13.1).
	Addr string `json:"addr"`
	// Database is the data file. It lives in the data directory by default.
	// Network filesystems and cloud-synchronised folders
	// are unsupported — SQLite corrupts on both.
	Database string `json:"database"`

	Snapshots Snapshots `json:"snapshots"`

	// MCP is the agent interface. Off by default: it widens the credential
	// surface of an instance whose owner has not asked for an agent
	// (SPEC.md §14.6). While it is disabled the path is not served and an
	// agent token authenticates nothing.
	MCP MCP `json:"mcp"`

	LiveUpdates LiveUpdates `json:"liveUpdates"`

	Images Images `json:"images"`

	Updates Updates `json:"updates"`
}

type Snapshots struct {
	// Enabled is true by default, including for a solo user who has never
	// considered backups (SPEC.md §13.3).
	Enabled  bool   `json:"enabled"`
	Dir      string `json:"dir"`
	Interval string `json:"interval"`
	Keep     int    `json:"keep"`
	// Replica is a second directory, ideally on another machine, that the
	// write-ahead log is copied to continuously, so the database can be
	// restored to any moment in the last Interval × Keep. Off by default.
	Replica string `json:"replica"`
}

type MCP struct {
	Enabled bool `json:"enabled"`
}

type LiveUpdates struct {
	// HiddenTabGrace is how long a tab nobody is looking at keeps its stream
	// open. Past it the stream closes and resumes from its cursor when the tab
	// is shown again (SPEC.md §12.4). "0s" closes it at once.
	HiddenTabGrace string `json:"hiddenTabGrace"`
}

type Images struct {
	// MaxMB bounds a picture pasted into a description or a comment. Pictures
	// are kept in the database, so a backup is still one file; 0 turns
	// pasting them off.
	MaxMB int64 `json:"maxMB"`
}

type Updates struct {
	// Check asks GitHub every three hours whether a newer release exists, and
	// the administration screen says so. It sends nothing but the request.
	Check bool `json:"check"`
	// Automatic installs checked releases on writable standalone binaries.
	// Deprecated: an administrator sets it in Administration → Instance
	// (DEV-172). Until one does, this applies.
	Automatic bool `json:"automatic"`
}

// Default is what an instance with data directory dir runs with when nothing
// is configured.
func Default(dir string) Config {
	return Config{
		Addr:     "127.0.0.1:8080",
		Database: filepath.Join(dir, "campfire.db"),
		Snapshots: Snapshots{
			Enabled:  true,
			Dir:      filepath.Join(dir, "snapshots"),
			Interval: "6h",
			Keep:     14,
		},
		LiveUpdates: LiveUpdates{HiddenTabGrace: "1m"},
		Images:      Images{MaxMB: 10},
		Updates:     Updates{Check: true},
	}
}

// DataDir is the operating system's data directory for this application, used
// unless -data names another.
func DataDir() string {
	switch runtime.GOOS {
	case "windows":
		if v := os.Getenv("LocalAppData"); v != "" {
			return filepath.Join(v, "Campfire")
		}
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "Library", "Application Support", "Campfire")
		}
	default:
		if v := os.Getenv("XDG_DATA_HOME"); v != "" {
			return filepath.Join(v, "campfire")
		}
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, ".local", "share", "campfire")
		}
	}
	return "campfire-data"
}

// Path is where the configuration file in data directory dir is looked for.
func Path(dir string) string { return filepath.Join(dir, "campfire.json") }

// Load reads the file at path, filling anything absent from Default(dir). A
// missing file is not an error: an instance with no configuration is the
// individual profile, and it must start without one.
func Load(path, dir string) (Config, error) {
	cfg := Default(dir)
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if c.Database == "" {
		return errors.New("database path is empty")
	}
	if c.Snapshots.Enabled {
		if c.Snapshots.Dir == "" {
			return errors.New("snapshots are enabled but no directory is set")
		}
		if _, err := c.SnapshotInterval(); err != nil {
			return err
		}
		if c.Snapshots.Keep < 1 {
			return errors.New("snapshots.keep must be at least 1")
		}
	}
	if _, err := c.HiddenTabGrace(); err != nil {
		return err
	}
	if c.Images.MaxMB < 0 || c.Images.MaxMB > 100 {
		return errors.New("images.maxMB must be between 0 and 100")
	}
	if c.Updates.Automatic && !c.Updates.Check {
		return errors.New("updates.automatic requires updates.check")
	}
	return nil
}

func (c Config) HiddenTabGrace() (time.Duration, error) {
	if c.LiveUpdates.HiddenTabGrace == "" {
		return time.Minute, nil
	}
	d, err := time.ParseDuration(c.LiveUpdates.HiddenTabGrace)
	if err != nil {
		return 0, fmt.Errorf("liveUpdates.hiddenTabGrace: %w", err)
	}
	if d < 0 {
		return 0, errors.New("liveUpdates.hiddenTabGrace must not be negative")
	}
	return d, nil
}

// Retention is how far back a restore reaches: Keep snapshots, Interval apart.
// The replica keeps the same span, to any moment in it.
func (c Config) Retention() (time.Duration, error) {
	d, err := c.SnapshotInterval()
	return d * time.Duration(max(c.Snapshots.Keep, 1)), err
}

func (c Config) SnapshotInterval() (time.Duration, error) {
	if c.Snapshots.Interval == "" {
		return 6 * time.Hour, nil
	}
	d, err := time.ParseDuration(c.Snapshots.Interval)
	if err != nil {
		return 0, fmt.Errorf("snapshots.interval: %w", err)
	}
	if d < time.Minute {
		return 0, errors.New("snapshots.interval must be at least a minute")
	}
	return d, nil
}

// Write saves the configuration, creating the directory if needed. It is used
// by `campfire init` so that the file an operator edits already exists with
// every key in it.
func (c Config) Write(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(body, '\n'), 0o600)
}
