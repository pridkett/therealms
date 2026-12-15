package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pridkett/therealms/world"
)

var realmRequestID = regexp.MustCompile(`^[a-z2-7]{26}$`)

type managedRealm struct {
	id, directory, name string
	creation            []byte
	store               *store
	handler             http.Handler
	close               func()
}

type realmCatalog struct {
	root      *store
	config    Config
	directory string
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.RWMutex
	realms    map[string]*managedRealm
	order     []*managedRealm
	ticks     sync.WaitGroup
}

func openRealmCatalog(ctx context.Context, root *store, config Config, directory string) (*realmCatalog, error) {
	rows, err := root.db.QueryContext(ctx, "SELECT id, directory, name, creation FROM managed_realms ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lifetime, cancel := context.WithCancel(ctx)
	catalog := &realmCatalog{
		root: root, config: config, directory: directory,
		ctx: lifetime, cancel: cancel, realms: make(map[string]*managedRealm),
	}
	for rows.Next() {
		realm := new(managedRealm)
		if err := rows.Scan(&realm.id, &realm.directory, &realm.name, &realm.creation); err != nil {
			catalog.close()
			return nil, err
		}
		catalog.order = append(catalog.order, realm)
		catalog.realms[realm.id] = realm
	}
	if err := rows.Err(); err != nil {
		catalog.close()
		return nil, err
	}
	for _, realm := range catalog.order {
		if err := catalog.open(ctx, realm, false); err != nil {
			slog.Error("could not reopen managed world", "world", realm.id, "error", err)
			continue
		}
		catalog.startClock(realm)
	}
	return catalog, nil
}

func (c *realmCatalog) open(ctx context.Context, realm *managedRealm, creating bool) error {
	config := c.config
	config.WorldID = realm.id
	config.Database = filepath.Join(c.directory, realm.directory, "world.db")
	config.Seed = ""
	if !creating {
		if _, err := os.Stat(config.Database); err != nil {
			return err
		}
	}
	s, dbPath, closeStore, err := openRuntime(ctx, config, true)
	if err != nil {
		return err
	}
	realm.store, realm.handler, realm.close = s, s.routes(), closeStore
	if !creating {
		slog.Info("Managed Realms world ready", "world", realm.id, "database", dbPath, "socket", config.Socket)
	}
	return nil
}

// Keep provider latency off the world clock. Catalog shutdown cancels
// outstanding HTTP calls and joins the workers before closing SQLite.
func (c *realmCatalog) startDrafts(s *store) {
	if s.inference == nil || s.inference.endpoint == "" {
		return
	}
	c.ticks.Go(func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				s.draftLetter(c.ctx)
			}
		}
	})
}

func (c *realmCatalog) startClock(realm *managedRealm) {
	c.startDrafts(realm.store)
	c.ticks.Go(func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				if _, err := realm.store.tick(c.ctx); err != nil && c.ctx.Err() == nil {
					slog.Error("could not advance managed world calendar", "world", realm.id, "error", err)
				}
			}
		}
	})
}

func (c *realmCatalog) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancel()
	c.ticks.Wait()
	for _, realm := range c.order {
		if realm.close != nil {
			realm.close()
		}
	}
}

func (c *realmCatalog) profiles(ctx context.Context) ([]world.RealmProfile, error) {
	root, err := c.root.realmProfile(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.RLock()
	realms := append([]*managedRealm(nil), c.order...)
	c.mu.RUnlock()
	profiles := []world.RealmProfile{root}
	for _, realm := range realms {
		profile := world.RealmProfile{ID: realm.id, Name: realm.name}
		if realm.store != nil {
			if saved, err := realm.store.realmProfile(ctx); err == nil {
				profile = saved
			}
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

func (c *realmCatalog) create(ctx context.Context, request world.CreateRealm) (world.RealmProfile, error) {
	if request.ParentID != c.root.worldID {
		return world.RealmProfile{}, errWorld
	}
	name := strings.TrimSpace(request.Name)
	if !world.ValidRealmName(name) || !realmRequestID.MatchString(request.RequestID) ||
		request.PlayerLimit != nil && *request.PlayerLimit < 0 || request.Movement != nil && !request.Movement.ValidPolicy() {
		return world.RealmProfile{}, errInput
	}
	request.Name = name
	creation, err := json.Marshal(request)
	if err != nil {
		return world.RealmProfile{}, err
	}
	id := "realm-" + request.RequestID
	if id == c.root.worldID {
		return world.RealmProfile{}, errInput
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ctx.Err(); err != nil {
		return world.RealmProfile{}, err
	}
	if existing := c.realms[id]; existing != nil {
		if !bytes.Equal(existing.creation, creation) {
			return world.RealmProfile{}, errRealmCreateReplay
		}
		if existing.store == nil {
			return world.RealmProfile{}, errManagedRealmUnavailable
		}
		return existing.store.realmProfile(ctx)
	}
	if err := os.MkdirAll(c.directory, 0o700); err != nil {
		return world.RealmProfile{}, err
	}
	dir, err := os.MkdirTemp(c.directory, "world-")
	if err != nil {
		return world.RealmProfile{}, err
	}
	realm := &managedRealm{id: id, name: name, directory: filepath.Base(dir), creation: creation}
	published := false
	defer func() {
		if !published {
			if realm.close != nil {
				realm.close()
			}
			_ = os.RemoveAll(dir)
		}
	}()
	if err := c.open(ctx, realm, true); err != nil {
		return world.RealmProfile{}, err
	}
	profile := world.RealmProfile{ID: id, Name: name, Cover: world.DefaultWorldCover}
	if err := realm.store.updateRealm(ctx, world.UpdateRealm{
		ID: id, Settings: &world.RealmSettings{Name: name, PlayerLimit: request.PlayerLimit},
	}); err != nil {
		return world.RealmProfile{}, err
	}
	if rules := request.Movement; rules != nil && *rules != world.DefaultMovementRules() {
		if _, err := realm.store.db.ExecContext(ctx, `
			INSERT INTO movement_rules (world_id, effective_day, units_per_hex, daily_hexes)
			SELECT world_id, board_day, ?, ? FROM board_calendar WHERE world_id = ?`,
			rules.UnitsPerHex, rules.DailyHexes, id); err != nil {
			return world.RealmProfile{}, err
		}
	}
	if _, err := c.root.db.ExecContext(ctx, "INSERT INTO managed_realms (id, directory, name, creation) VALUES (?, ?, ?, ?)",
		id, realm.directory, name, creation); err != nil {
		return world.RealmProfile{}, err
	}
	published = true
	c.realms[id] = realm
	c.order = append(c.order, realm)
	c.startClock(realm)
	slog.Info("Created managed Realms world", "world", realm.id, "database", filepath.Join(dir, "world.db"), "socket", c.config.Socket)
	return profile, nil
}

var (
	errManagedRealmUnavailable = errors.New("this world is currently unavailable")
	errRealmCreateReplay       = errors.New("world creation request ID was already used with different settings")
)

func (c *realmCatalog) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/realms", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != c.root.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		profiles, err := c.profiles(r.Context())
		writeResponse(w, profiles, err)
	})
	mux.HandleFunc("POST /v1/admin/realms", func(w http.ResponseWriter, r *http.Request) {
		var request world.CreateRealm
		if err := decode(w, r, &request); err != nil {
			writeResponse(w, nil, err)
			return
		}
		profile, err := c.create(r.Context(), request)
		if err != nil && !errors.Is(err, errInput) && !errors.Is(err, errWorld) && !errors.Is(err, errRealmCreateReplay) {
			slog.Error("could not create managed world", "name", request.Name, "error", err)
		}
		writeResponse(w, profile, err)
	})
	mux.HandleFunc("/realms/{id}/v1/{route...}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		c.mu.RLock()
		realm := c.realms[id]
		c.mu.RUnlock()
		if realm == nil {
			writeResponse(w, nil, errWorld)
			return
		}
		if realm.handler == nil {
			writeResponse(w, nil, errManagedRealmUnavailable)
			return
		}
		http.StripPrefix(fmt.Sprintf("/realms/%s", id), realm.handler).ServeHTTP(w, r)
	})
	mux.Handle("/", c.root.routes())
	return mux
}
