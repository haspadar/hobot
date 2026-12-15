package hobot

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const discoveryReplayLifetime = 7 * 24 * time.Hour
const discoveryReplayLimit = 64 * 1024

var errDiscoveryReplayExpired = errors.New("replay record expired; run discover again")

type discoveryReplay struct {
	BrowserMode  string    `json:"browser_mode,omitempty"`
	SolverName   string    `json:"solver_name,omitempty"`
	SolverDigest string    `json:"solver_digest,omitempty"`
	Version      int       `json:"version"`
	Created      time.Time `json:"created"`
	Operation    Operation `json:"operation"`
}

func validReplayID(id string) bool {
	if len(id) != 24 {
		return false
	}
	for _, c := range id {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

func replayDirectory() (*os.Root, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, errors.New("cannot locate replay directory")
	}
	path := filepath.Join(config, "hobot", "replays")
	if err := os.MkdirAll(path, 0700); err != nil {
		return nil, errors.New("cannot create private replay directory")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("replay directory must be private (mode 0700), not a symlink")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, errors.New("cannot open replay directory")
	}
	current, err := root.Stat(".")
	if err != nil || !os.SameFile(info, current) {
		_ = root.Close()
		return nil, errors.New("replay directory changed")
	}
	return root, nil
}

func safeReplayOperation(o Operation) bool {
	if o.Request == nil || o.Requests != nil || len(o.Steps) != 0 || len(o.Request.Body) != 0 || o.Result != nil || o.Results != nil {
		return false
	}
	if !validURL(o.Request.URL) || sensitiveDiagnosticURL(o.Request.URL) || diagnosticURL(o.Request.URL) != o.Request.URL {
		return false
	}
	if o.Mode != "plain" && o.Mode != "browser" {
		return false
	}
	// Discovery only captures these three portable, noncredential headers.
	for key, value := range o.Request.Headers {
		if key != "User-Agent" && key != "Accept" && key != "Accept-Language" {
			return false
		}
		if strings.ContainsAny(value, "\r\n\x00\x1b") {
			return false
		}
	}
	return o.Request.Method == "" || o.Request.Method == "GET"
}

type discoveryReplayStore struct {
	root *os.Root
	err  error
}

func (s *discoveryReplayStore) close() {
	if s.root != nil {
		_ = s.root.Close()
		s.root = nil
	}
}

func saveDiscoveryReplay(operation Operation, solver diagnosticSolver) (string, error) {
	store := &discoveryReplayStore{}
	defer store.close()
	return store.save(operation, solver)
}

func (s *discoveryReplayStore) save(operation Operation, solver diagnosticSolver) (string, error) {
	return s.saveMode(operation, solver, false)
}

func (s *discoveryReplayStore) saveMode(operation Operation, solver diagnosticSolver, headed bool) (string, error) {
	operation = operation.wireOperation()
	if operation.Request != nil && operation.Request.Cloudflare && solver.Name == "" {
		return "", errors.New("one-off solver override cannot be replayed locally; configure a named solver and run discover again")
	}
	if !safeReplayOperation(operation) || !safeReplaySolver(operation, solver.Name, solverDigest(solver)) {
		return "", errors.New("operation is not safe for local replay")
	}
	if err := operation.validate(); err != nil {
		return "", errors.New("operation is not valid for local replay")
	}
	if s.err != nil {
		return "", s.err
	}
	if s.root == nil {
		s.root, s.err = replayDirectory()
		if s.err != nil {
			return "", s.err
		}
		cleanupDiscoveryReplays(s.root, time.Now().UTC())
	}
	root, now := s.root, time.Now().UTC()
	mode := "headless"
	if headed {
		mode = "headed"
	}
	data, err := json.Marshal(discoveryReplay{BrowserMode: mode, SolverName: solver.Name, SolverDigest: solverDigest(solver), Version: 2, Created: now, Operation: operation})
	if err != nil || len(data) > discoveryReplayLimit {
		return "", errors.New("cannot encode replay operation")
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", errors.New("cannot allocate replay ID")
	}
	id := hex.EncodeToString(random[:])
	temp := "." + id + ".tmp"
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", errors.New("cannot create replay record")
	}
	defer func() { _ = root.Remove(temp) }()
	_, writeErr := file.Write(data)
	syncErr, closeErr := file.Sync(), file.Close()
	if errors.Join(writeErr, syncErr, closeErr) != nil {
		return "", errors.New("cannot write replay record")
	}
	if err := root.Rename(temp, id+".json"); err != nil {
		return "", errors.New("cannot commit replay record")
	}
	return id, nil
}

func readDiscoveryReplay(id string) (discoveryReplay, error) {
	if !validReplayID(id) {
		return discoveryReplay{}, errors.New("invalid replay ID: expected 24 lowercase hexadecimal characters")
	}
	root, err := replayDirectory()
	if err != nil {
		return discoveryReplay{}, err
	}
	defer func() { _ = root.Close() }()
	record, err := readReplayRecord(root, id+".json", time.Now())
	if err != nil {
		return discoveryReplay{}, err
	}
	return record, nil
}

func readReplayRecord(root *os.Root, name string, now time.Time) (discoveryReplay, error) {
	invalid := errors.New("replay record is invalid, unsafe or expired; run discover again")
	info, err := root.Lstat(name)
	if err != nil {
		return discoveryReplay{}, errors.New("replay record not found; run discover again")
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > discoveryReplayLimit {
		return discoveryReplay{}, invalid
	}
	file, err := root.Open(name)
	if err != nil {
		return discoveryReplay{}, invalid
	}
	defer func() { _ = file.Close() }()
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return discoveryReplay{}, invalid
	}
	data, err := io.ReadAll(io.LimitReader(file, discoveryReplayLimit+1))
	if err != nil || len(data) > discoveryReplayLimit {
		return discoveryReplay{}, invalid
	}
	var record discoveryReplay
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&record) != nil || decoder.Decode(new(any)) != io.EOF {
		return discoveryReplay{}, invalid
	}
	if !record.Created.IsZero() && now.Sub(record.Created) > discoveryReplayLifetime {
		return discoveryReplay{}, errDiscoveryReplayExpired
	}
	if !record.validBrowserMode() || record.Created.IsZero() || record.Created.After(now.Add(time.Minute)) || !safeReplayOperation(record.Operation) || !safeReplaySolver(record.Operation, record.SolverName, record.SolverDigest) {
		return discoveryReplay{}, invalid
	}
	if err := record.Operation.validate(); err != nil {
		return discoveryReplay{}, invalid
	}
	return record, nil
}

func cleanupDiscoveryReplays(root *os.Root, now time.Time) {
	dir, err := root.Open(".")
	if err != nil {
		return
	}
	defer func() { _ = dir.Close() }()
	for {
		entries, err := dir.ReadDir(128)
		for _, entry := range entries {
			name := entry.Name()
			isRecord := strings.HasSuffix(name, ".json") && validReplayID(strings.TrimSuffix(name, ".json"))
			isTemp := strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp") && validReplayID(strings.TrimSuffix(strings.TrimPrefix(name, "."), ".tmp"))
			if !isRecord && !isTemp {
				continue
			}
			info, err := root.Lstat(name)
			if err == nil && info.Mode().IsRegular() {
				expired := now.Sub(info.ModTime()) > discoveryReplayLifetime
				if isRecord && !expired {
					_, readErr := readReplayRecord(root, name, now)
					expired = errors.Is(readErr, errDiscoveryReplayExpired)
				}
				if expired {
					_ = root.Remove(name)
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func safeReplaySolver(o Operation, name, digest string) bool {
	if !o.Request.Cloudflare {
		return name == "" && digest == ""
	}
	if name == "" || len(digest) != 64 {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func solverDigest(solver diagnosticSolver) string {
	if solver.URL == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(solver.URL))
	return hex.EncodeToString(digest[:])
}

func replaySolver(record discoveryReplay, config configuration) (string, error) {
	for _, solver := range config.Diagnose.Solvers {
		if solver.Name == record.SolverName && solverDigest(solver) == record.SolverDigest {
			return solver.URL, nil
		}
	}
	return "", errors.New("saved solver is missing or changed; restore diagnostic configuration or run discover again without a one-off solver override")
}

// Version 1 predates mode selection and always launched headed Chromium.
func (r discoveryReplay) headed() bool { return r.Version == 1 || r.BrowserMode == "headed" }
func (r discoveryReplay) validBrowserMode() bool {
	return (r.Version == 1 && r.BrowserMode == "") || (r.Version == 2 && (r.BrowserMode == "headless" || r.BrowserMode == "headed"))
}
