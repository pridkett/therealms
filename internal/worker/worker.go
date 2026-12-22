package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/pridkett/therealms/internal/armybattle"
	"github.com/pridkett/therealms/internal/camp"
	"github.com/pridkett/therealms/internal/caravan"
	"github.com/pridkett/therealms/internal/civic"
	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/formation"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/outpost"
	"github.com/pridkett/therealms/internal/realmsmail"
	"github.com/pridkett/therealms/internal/siege"
	"github.com/pridkett/therealms/internal/temple"
	"github.com/pridkett/therealms/internal/town"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
	"golang.org/x/sys/unix"
)

type Config struct {
	Inference            *InferenceConfig
	Database             string
	Socket               string
	WorldID              string
	Seed                 string
	BoardZone            string
	BoardReset           string
	BoardZoneFallback    string
	AllowedAncestries    string
	Now                  func() time.Time
	BattleDecisionWindow time.Duration
}

// Run serves an installation and its managed worlds until the supervisor cancels ctx.
func Run(ctx context.Context, config Config) error {
	if !validID.MatchString(config.WorldID) || config.Database == "" || config.Socket == "" {
		return errors.New("serve requires a valid world ID, database path and socket path")
	}
	if config.BattleDecisionWindow < 0 {
		return errors.New("the shared battle decision timeout cannot be negative")
	}
	s, dbPath, closeStore, err := openRuntime(ctx, config, false)
	if err != nil {
		return err
	}
	defer closeStore()
	realms, err := openRealmCatalog(ctx, s, config, dbPath+".realms")
	if err != nil {
		return err
	}
	defer realms.close()
	realms.startDrafts(s)

	listener, socketLock, err := listen(config.Socket)
	if err != nil {
		return fmt.Errorf("open world socket: %w", err)
	}
	defer socketLock.Close()
	defer listener.Close()
	slog.Info("Realms world worker ready", "world", config.WorldID, "database", dbPath, "socket", config.Socket)

	server := &http.Server{
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler:           realms.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	defer server.Close()
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()

	mailCtx, cancelMail := context.WithCancel(ctx)
	mailDone := make(chan struct{})
	go func() {
		defer close(mailDone)
		s.mail.Run(mailCtx)
	}()
	defer func() {
		cancelMail()
		<-mailDone
	}()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			if _, err := s.tick(ctx); err != nil && ctx.Err() == nil {
				return fmt.Errorf("advance world calendar: %w", err)
			}
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return server.Shutdown(shutdownCtx)
		}
	}
}

func openRuntime(ctx context.Context, config Config, managed bool) (*store, string, func(), error) {
	ancestries, err := realmAncestries(config.AllowedAncestries)
	if err != nil {
		return nil, "", nil, err
	}
	dbPath, err := storagePath(config.Database)
	if err != nil {
		return nil, "", nil, fmt.Errorf("prepare database path: %w", err)
	}
	lock, err := acquireLock(dbPath + ".lock")
	if err != nil {
		return nil, "", nil, fmt.Errorf("acquire world writer: %w", err)
	}
	s, err := openStore(ctx, dbPath, config.WorldID)
	if err != nil {
		_ = lock.Close()
		return nil, "", nil, fmt.Errorf("open world database: %w", err)
	}
	closeMail := func() {}
	closeStore := func() {
		closeMail()
		_ = s.db.Close()
		_ = lock.Close()
	}
	opened := false
	defer func() {
		if !opened {
			closeStore()
		}
	}()
	s.inference = config.Inference
	s.ancestries = ancestries
	s.battleDecisionWindow = config.BattleDecisionWindow
	if config.Now != nil {
		s.now = config.Now
	}
	if managed {
		s.mail = realmsmail.OpenLocal(s.db, s.worldID, s.now)
	} else {
		s.mail, closeMail = realmsmail.Open(s.db, s.worldID, s.now)
	}
	if err := s.initializeCalendar(ctx, config.BoardZone, config.BoardReset, config.BoardZoneFallback); err != nil {
		return nil, "", nil, fmt.Errorf("initialize world calendar: %w", err)
	}
	if err := s.initializeRegion(ctx, config.Seed); err != nil {
		return nil, "", nil, fmt.Errorf("initialize world region: %w", err)
	}
	if err := s.initializeTownEconomies(ctx); err != nil {
		return nil, "", nil, fmt.Errorf("initialize town economies: %w", err)
	}
	if err := s.initializeCourts(ctx); err != nil {
		return nil, "", nil, fmt.Errorf("initialize courts after occupation: %w", err)
	}
	if err := s.restoreBattleClocks(ctx); err != nil {
		return nil, "", nil, fmt.Errorf("restore battle clocks: %w", err)
	}
	if _, err := s.tick(ctx); err != nil {
		return nil, "", nil, fmt.Errorf("catch up world calendar: %w", err)
	}

	s.checkInference(ctx)
	opened = true
	return s, dbPath, closeStore, nil
}

func storagePath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	path = filepath.Join(dir, filepath.Base(path))
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
		info, err = os.Stat(path)
		if err != nil {
			return "", err
		}
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	return path, nil
}

func acquireLock(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, fmt.Errorf("another worker holds %s", path)
		}
		return nil, err
	}
	return file, nil
}

func listen(path string) (*net.UnixListener, *os.File, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	var info unix.Stat_t
	if err := unix.Stat(dir, &info); err != nil {
		return nil, nil, err
	}
	if int(info.Uid) != os.Geteuid() || info.Mode&0o077 != 0 {
		return nil, nil, fmt.Errorf("socket directory %s must be private to the service account (mode 0700)", dir)
	}

	lock, err := acquireLock(path + ".lock")
	if err != nil {
		return nil, nil, err
	}
	listener, err := listenLocked(path)
	if err != nil {
		lock.Close()
		return nil, nil, err
	}
	return listener, lock, nil
}

func listenLocked(path string) (*net.UnixListener, error) {
	info, err := os.Lstat(path)
	switch {
	case err == nil:
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("%s already exists and is not a socket", path)
		}
		conn, err := net.DialTimeout("unix", path, time.Second)
		if err == nil {
			conn.Close()
			return nil, fmt.Errorf("socket %s is already in use", path)
		}
		if !errors.Is(err, unix.ECONNREFUSED) {
			return nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}

func (s *store) routes() http.Handler {
	mux := http.NewServeMux()
	s.realmConfigurationRoutes(mux)
	s.operatorRoutes(mux)
	s.operatorDayRoutes(mux)
	s.operatorPlayerRoutes(mux)
	s.operatorCharacterRoutes(mux)
	s.clockRoutes(mux)
	if s.mail != nil {
		s.mailRoutes(mux, s.mail)
	}
	s.rulerRoutes(mux)
	s.westgateRoutes(mux)
	s.orchardRoutes(mux)
	s.signatureRoutes(mux)
	s.duelRoutes(mux)
	s.missionRoutes(mux)
	s.travelRoutes(mux)
	s.socialRoutes(mux)
	s.rendezvousRoutes(mux)
	s.templeRoutes(mux)
	s.townRoutes(mux)
	s.tradeRoutes(mux)
	s.marketPackRoutes(mux)
	s.armyRoutes(mux)
	s.fieldBattleRoutes(mux)
	s.siegeRoutes(mux)
	s.courtRoutes(mux)
	s.civicRoutes(mux)
	mux.HandleFunc("POST /v1/frontier/survey", westgateHandler(s.frontierSurvey))
	s.founderRoutes(mux)
	s.recruitmentRoutes(mux)
	s.instructionRoutes(mux)
	s.equipmentRoutes(mux)
	s.chestRoutes(mux)
	s.artRoutes(mux)
	s.contentRoutes(mux)
	s.campRoutes(mux)
	mux.Handle("/mcp", s.brokerMCP())
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != s.worldID {
			writeResponse(w, nil, errWorld)
			return
		}
		err := s.db.PingContext(r.Context())
		writeResponse(w, world.Status{WorldID: s.worldID, SchemaVersion: len(migrations)}, err)
	})
	mux.HandleFunc("POST /v1/snapshot", func(w http.ResponseWriter, r *http.Request) {
		var scope world.Scope
		if err := decode(w, r, &scope); err != nil {
			writeResponse(w, nil, err)
			return
		}
		snapshot, err := s.snapshot(r.Context(), scope)
		writeResponse(w, snapshot, err)
	})
	mux.HandleFunc("POST /v1/commands/spend-movement", func(w http.ResponseWriter, r *http.Request) {
		var command world.SpendMovement
		if err := decode(w, r, &command); err != nil {
			writeResponse(w, nil, err)
			return
		}
		receipt, err := s.spendMovement(r.Context(), command)
		writeResponse(w, receipt, err)
	})
	return mux
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return errInput
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errInput
	}
	return nil
}

func writeResponse(w http.ResponseWriter, reply any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		status, code, message := http.StatusInternalServerError, "worker_error", "world worker failed to process the request"
		switch {
		case errors.Is(err, errPolicy):
			status, code, message = http.StatusConflict, "inference_policy", err.Error()
		case errors.Is(err, errNPCChanged):
			status, code, message = http.StatusConflict, "npc_changed", err.Error()
		case errors.Is(err, errWorld):
			status, code, message = http.StatusNotFound, "wrong_world", err.Error()
		case errors.Is(err, errOwner):
			status, code, message = http.StatusForbidden, "wrong_owner", err.Error()
		case errors.Is(err, errSession):
			status, code, message = http.StatusForbidden, "invalid_session", err.Error()
		case errors.Is(err, errTerminalController):
			status, code, message = http.StatusConflict, "active_terminal", err.Error()
		case errors.Is(err, errMCPController):
			status, code, message = http.StatusConflict, "active_mcp", err.Error()
		case errors.Is(err, errNoRuler):
			status, code, message = http.StatusConflict, "no_ruler", err.Error()
		case errors.Is(err, errSelectRuler):
			status, code, message = http.StatusConflict, "selection_required", err.Error()
		case errors.Is(err, errManagedRealmUnavailable):
			status, code, message = http.StatusServiceUnavailable, "realm_unavailable", err.Error()
		case errors.Is(err, errRealmFull):
			status, code, message = http.StatusConflict, "realm_full", err.Error()
		case errors.Is(err, errRosterLimit), errors.Is(err, errRulerDisabled):
			status, code, message = http.StatusConflict, "ruler_limit", err.Error()
		case errors.Is(err, errCreateReplay), errors.Is(err, errRealmCreateReplay):
			status, code, message = http.StatusConflict, "creation_id_conflict", err.Error()
		case errors.Is(err, errCommandID):
			status, code, message = http.StatusConflict, "command_id_conflict", err.Error()
		case errors.Is(err, errEffectID):
			status, code, message = http.StatusConflict, "campaign_effect_conflict", err.Error()
		case errors.Is(err, errPastEffect):
			status, code, message = http.StatusConflict, "past_campaign_effect", err.Error()
		case errors.Is(err, errInviteMissing):
			status, code, message = http.StatusNotFound, "invite_unavailable", err.Error()
		case errors.Is(err, errInviteState):
			status, code, message = http.StatusConflict, "invite_changed", err.Error()
		case errors.Is(err, errMeetFirst):
			status, code, message = http.StatusConflict, "invite_meet_first", err.Error()
		case errors.Is(err, errRosterLocked), errors.Is(err, errDuelRoster):
			status, code, message = http.StatusConflict, "party_locked", err.Error()
		case errors.Is(err, errFollowing):
			status, code, message = http.StatusConflict, "following", err.Error()
		case errors.Is(err, errNoTemple), errors.Is(err, errTemplePrice), errors.Is(err, temple.ErrTreatment):
			status, code, message = http.StatusConflict, "temple_unavailable", err.Error()
		case errors.Is(err, civic.ErrControl), errors.Is(err, civic.ErrDemolition), errors.Is(err, civic.ErrRefugees):
			status, code, message = http.StatusConflict, "civic_order_unavailable", err.Error()
		case errors.Is(err, court.ErrExile), errors.Is(err, court.ErrHolding), errors.Is(err, court.ErrReserve), errors.Is(err, court.ErrGrant), errors.Is(err, court.ErrDays):
			status, code, message = http.StatusConflict, "court_order_unavailable", err.Error()
		case errors.Is(err, siege.ErrSite), errors.Is(err, siege.ErrClock), errors.Is(err, siege.ErrEnded), errors.Is(err, siege.ErrWagon), errors.Is(err, siege.ErrDuration):
			status, code, message = http.StatusConflict, "siege_order_unavailable", err.Error()
		case errors.Is(err, errFieldSite), errors.Is(err, errFieldUnavailable), errors.Is(err, errFieldRevision),
			errors.Is(err, armybattle.ErrOrder), errors.Is(err, armybattle.ErrTile), errors.Is(err, armybattle.ErrTarget):
			status, code, message = http.StatusConflict, "field_order_unavailable", err.Error()
		case errors.Is(err, errArmyRevision), errors.Is(err, formation.ErrBarracks), errors.Is(err, formation.ErrPasture),
			errors.Is(err, formation.ErrUnit), errors.Is(err, formation.ErrOrders), errors.Is(err, formation.ErrSupplies), errors.Is(err, formation.ErrRoute):
			status, code, message = http.StatusConflict, "army_order_unavailable", err.Error()
		case errors.Is(err, errConvoyWatch), errors.Is(err, caravan.ErrRoute), errors.Is(err, caravan.ErrTerms), errors.Is(err, caravan.ErrVehicle),
			errors.Is(err, caravan.ErrCapture), errors.Is(err, caravan.ErrCargo),
			errors.Is(err, outpost.ErrSite), errors.Is(err, errStoresQueued), errors.Is(err, outpost.ErrStores), errors.Is(err, outpost.ErrHouseholds), errors.Is(err, outpost.ErrSupply), errors.Is(err, outpost.ErrStanding):
			status, code, message = http.StatusConflict, "trade_order_unavailable", err.Error()
		case errors.Is(err, town.ErrRevision), errors.Is(err, town.ErrStock), errors.Is(err, town.ErrProject),
			errors.Is(err, town.ErrGuildPrerequisite), errors.Is(err, town.ErrSchoolSlots),
			errors.Is(err, town.ErrReserve), errors.Is(err, town.ErrPriority), errors.Is(err, town.ErrUnfounded), errors.Is(err, errTownOccupied):
			status, code, message = http.StatusConflict, "town_order_unavailable", err.Error()
		case errors.Is(err, errPactAccess):
			status, code, message = http.StatusNotFound, "pact_unavailable", err.Error()
		case errors.Is(err, errPactRevision), errors.Is(err, errPactState):
			status, code, message = http.StatusConflict, "pact_changed", err.Error()
		case errors.Is(err, errFoundingSurvey):
			status, code, message = http.StatusConflict, "founding_survey_changed", err.Error()
		case errors.Is(err, errRecruitVenue):
			status, code, message = http.StatusConflict, "recruitment_location", err.Error()
		case errors.Is(err, errRecruitLimit):
			status, code, message = http.StatusConflict, "recruitment_roster", err.Error()
		case errors.Is(err, errRecruitOffer):
			status, code, message = http.StatusConflict, "recruitment_changed", err.Error()
		case errors.Is(err, errRecruitRolls):
			status, code, message = http.StatusConflict, "recruitment_rerolls", err.Error()
		case errors.Is(err, errChestAccess):
			status, code, message = http.StatusConflict, "chest_access", err.Error()
		case errors.Is(err, errChestItem):
			status, code, message = http.StatusConflict, "chest_item", err.Error()
		case isEquipmentError(err):
			status, code, message = http.StatusConflict, "equipment_unavailable", err.Error()
		case errors.Is(err, errInstructionGuild):
			status, code, message = http.StatusConflict, "instruction_location", err.Error()
		case errors.Is(err, errInstructionTuition), errors.Is(err, errInstructionTeaching), errors.Is(err, founder.ErrTraining), errors.Is(err, founder.ErrInduction):
			status, code, message = http.StatusConflict, "instruction_unavailable", err.Error()
		case errors.Is(err, errContentInvalid):
			status, code, message = http.StatusBadRequest, "content_invalid", err.Error()
		case errors.Is(err, errContentVersion):
			status, code, message = http.StatusConflict, "content_version_conflict", err.Error()
		case errors.Is(err, errMissionUnavailable):
			status, code, message = http.StatusConflict, "mission_offer_changed", err.Error()
		case errors.Is(err, errTravelRevision):
			status, code, message = http.StatusConflict, "travel_revision", err.Error()
		case errors.Is(err, errTravelBudget):
			status, code, message = http.StatusConflict, "travel_budget", err.Error()
		case errors.Is(err, errTravelInterior):
			status, code, message = http.StatusConflict, "travel_in_expedition", err.Error()
		case errors.Is(err, errUnsafeTravel), errors.Is(err, travel.ErrBlocked):
			status, code, message = http.StatusBadRequest, "travel_blocked", err.Error()
		case errors.Is(err, errWestgateNoMovement):
			status, code, message = http.StatusConflict, "westgate_movement", err.Error()
		case errors.Is(err, errSiteRevision), errors.Is(err, errWestgateRevision):
			status, code, message = http.StatusConflict, "westgate_revision", err.Error()
		case duelRuleError(err):
			status, code, message = http.StatusConflict, "duel", err.Error()
		case errors.Is(err, errDuelRevision):
			status, code, message = http.StatusConflict, "duel_revision", err.Error()
		case errors.Is(err, errBattleRelief):
			status, code, message = http.StatusConflict, "battle_relief", err.Error()
		case errors.Is(err, errWestgateMissing):
			status, code, message = http.StatusConflict, "westgate_missing", err.Error()
		case errors.Is(err, errSignatureOver), errors.Is(err, errSignatureMissing):
			status, code, message = http.StatusConflict, "signature_missing", err.Error()
		case errors.Is(err, errOrchardMissing):
			status, code, message = http.StatusConflict, "orchard_missing", err.Error()
		case errors.Is(err, errSharedCompany):
			status, code, message = http.StatusConflict, "shared_company_required", err.Error()
		case errors.Is(err, errUnfoundedCompany):
			status, code, message = http.StatusConflict, "unfounded_company", err.Error()
		case errors.Is(err, expedition.ErrIllegal):
			status, code, message = http.StatusBadRequest, "westgate_illegal", err.Error()
		case errors.Is(err, errCampRevision):
			status, code, message = http.StatusConflict, "camp_revision", err.Error()
		case errors.Is(err, camp.ErrAction):
			status, code, message = http.StatusConflict, "camp_unavailable", err.Error()
		case errors.Is(err, errInput):
			status, code, message = http.StatusBadRequest, "invalid_request", err.Error()
		default:
			slog.Error("world worker request failed", "error", err)
		}
		w.WriteHeader(status)
		reply = world.RemoteError{Code: code, Message: message}
	}
	if err := json.NewEncoder(w).Encode(reply); err != nil {
		slog.Debug("world worker could not send reply", "error", err)
	}
}
