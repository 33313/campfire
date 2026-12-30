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
	Addr     string `json:"addr"`
	Database string `json:"database"`

	Snapshots Snapshots `json:"snapshots"`

	MCP MCP `json:"mcp"`

	LiveUpdates LiveUpdates `json:"liveUpdates"`

	Images Images `json:"images"`
	Videos Images `json:"videos"`

	Updates Updates `json:"updates"`
}

type Snapshots struct {
	Enabled  bool   `json:"enabled"`
	Dir      string `json:"dir"`
	Interval string `json:"interval"`
	Keep     int    `json:"keep"`
	Replica  string `json:"replica"`
}

type MCP struct {
	Enabled bool `json:"enabled"`
}

type LiveUpdates struct {
	HiddenTabGrace string `json:"hiddenTabGrace"`
}

type Images struct {
	MaxMB int64 `json:"maxMB"`
}

type Updates struct {
	Check     bool `json:"check"`
	Automatic bool `json:"automatic,omitempty"`
}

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
		Videos:      Images{MaxMB: 500},
		Updates:     Updates{Check: true},
	}
}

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

func Path(dir string) string { return filepath.Join(dir, "campfire.json") }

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
	if c.Videos.MaxMB < 0 || c.Videos.MaxMB > 10240 {
		return errors.New("videos.maxMB must be between 0 and 10240")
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

func (c Config) Write(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(path, append(body, '\n'))
}

func CanWrite(path string) error {
	tmp, _, err := createReplacement(path)
	if err != nil {
		return err
	}
	return errors.Join(tmp.Close(), os.Remove(tmp.Name()))
}

func replaceFile(path string, body []byte) error {
	tmp, target, err := createReplacement(path)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(body)
	if err == nil {
		err = tmp.Sync()
	}
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

func createReplacement(path string) (tmp *os.File, target string, err error) {
	target, mode := path, os.FileMode(0o600)
	old, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		info, statErr := old.Stat()
		resolved, linkErr := filepath.EvalSymlinks(path)
		if err := errors.Join(statErr, linkErr, old.Close()); err != nil {
			return nil, "", err
		}
		target, mode = resolved, info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, "", err
	}
	tmp, err = os.CreateTemp(filepath.Dir(target), ".campfire-config-")
	if err != nil {
		return nil, "", err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return nil, "", errors.Join(err, tmp.Close(), os.Remove(tmp.Name()))
	}
	return tmp, target, nil
}
