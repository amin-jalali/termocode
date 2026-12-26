package app

import (
	"os"
	"sync"
	"time"

	"github.com/amin-jalali/termocode/internal/features"
)

// Features (owner 2026-12-26): the big parts of termocode a user turns
// on or off (internal/features). currentFeatures is the state every gate
// reads: the laptop's views, palette, menus and keys, the web panel and
// the AI's tool groups. It reads config.json again only when the file
// changed (one stat), so a hand edit is seen and a gate is cheap.

type featuresKey struct {
	path, env string
	size      int64
	mod       time.Time
}

var featuresCache struct {
	sync.Mutex
	key featuresKey
	set features.Set
	ok  bool
}

// currentFeatures is the parts' state now.
func currentFeatures() features.Set {
	path, err := settingsConfigPath()
	if err != nil {
		return features.Defaults()
	}
	k := featuresKey{path: path, env: os.Getenv(features.EnvDefaults)}
	if fi, err := os.Stat(path); err == nil {
		k.size, k.mod = fi.Size(), fi.ModTime()
	}
	featuresCache.Lock()
	defer featuresCache.Unlock()
	if !featuresCache.ok || featuresCache.key != k {
		featuresCache.key, featuresCache.set, featuresCache.ok = k, features.Load(path), true
	}
	return featuresCache.set
}

// featuresForget drops the cached state: the next read loads the file.
func featuresForget() {
	featuresCache.Lock()
	featuresCache.ok = false
	featuresCache.Unlock()
}

// featureOn reports whether part id is on now.
func featureOn(id string) bool { return currentFeatures().On(id) }

// setFeature saves part id on or off in config.json; the next read sees
// it at once.
func setFeature(id string, on bool) error {
	path, err := settingsConfigPath()
	if err != nil {
		return err
	}
	err = features.Save(path, id, on)
	featuresForget()
	return err
}
