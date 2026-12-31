package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultsAreSafeAndBackedUp(t *testing.T) {
	cfg := Default(DataDir())
	if !strings.HasPrefix(cfg.Addr, "127.0.0.1:") {
		t.Fatalf("the default bind address is %q", cfg.Addr)
	}
	if !cfg.Snapshots.Enabled {
		t.Fatal("snapshots are off by default")
	}
	if cfg.MCP.Enabled {
		t.Fatal("the agent interface is on by default")
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("the defaults do not validate: %v", err)
	}
}

func TestAMissingFileIsNotAnError(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nothing-here.json"), DataDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != Default(DataDir()).Addr {
		t.Fatal("a missing file did not fall back to the defaults")
	}
}

func TestWriteThenLoadRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.json")
	want := Default(DataDir())
	want.Addr = "0.0.0.0:9000"
	want.MCP.Enabled = true
	want.Snapshots.Interval = "30m"
	want.LiveUpdates.HiddenTabGrace = "5m"
	if err := want.Write(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path, DataDir())
	if err != nil {
		t.Fatal(err)
	}
	if got.Addr != want.Addr || !got.MCP.Enabled || got.Snapshots.Interval != "30m" {
		t.Fatalf("round trip gave %+v", got)
	}
	d, err := got.SnapshotInterval()
	if err != nil || d.Minutes() != 30 {
		t.Fatalf("interval %v %v", d, err)
	}
	if g, err := got.HiddenTabGrace(); err != nil || g.Minutes() != 5 {
		t.Fatalf("hidden tab grace %v %v", g, err)
	}
	got.LiveUpdates.HiddenTabGrace = "-1s"
	if got.Validate() == nil {
		t.Fatal("a negative hidden tab grace was accepted")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("the configuration file is mode %v; it is readable by others", info.Mode().Perm())
		}
	}
}

func TestOnlyAnExistingChoiceKeepsADeprecatedSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.json")
	cfg := Default(DataDir())
	for _, automatic := range []bool{false, true} {
		cfg.Updates.Automatic = automatic
		if err := cfg.Write(path); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(body), "automatic") != automatic {
			t.Errorf("with updates.automatic %v, wrote %s", automatic, body)
		}
	}
}

func TestSavingReplacesTheFileBehindALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links and file modes differ on Windows")
	}
	dir := t.TempDir()
	path, link := filepath.Join(dir, "real.json"), filepath.Join(dir, "campfire.json")
	if err := os.WriteFile(path, []byte("{}"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := Default(dir).Write(link); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil || info.Size() < 10 || info.Mode().Perm() != 0o640 {
		t.Fatalf("the linked file: %v %v", info, err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was replaced: %v %v", info, err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 2 {
		t.Fatalf("files left behind: %v %v", left, err)
	}
}

func TestUnknownKeysAreRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campfire.json")
	os.WriteFile(path, []byte(`{"adress":"0.0.0.0:9000"}`), 0o600)
	if _, err := Load(path, DataDir()); err == nil {
		t.Fatal("a misspelled key was accepted")
	}
}

func TestBadSnapshotSettingsAreRejected(t *testing.T) {
	cfg := Default(DataDir())
	cfg.Snapshots.Interval = "3s"
	if err := cfg.Validate(); err == nil {
		t.Fatal("a three-second snapshot interval was accepted")
	}
	cfg = Default(DataDir())
	cfg.Snapshots.Keep = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("keeping zero snapshots was accepted")
	}
	cfg = Default(DataDir())
	cfg.Database = ""
	if err := cfg.Validate(); err == nil {
		t.Fatal("an empty database path was accepted")
	}
}
