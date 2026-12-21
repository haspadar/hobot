package hobot

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Managed aliases are configuration values, never DNS names or fixed ports.
const managedFlareSolverr = "http://flaresolverr.hobot.invalid"
const managedByparr = "http://byparr.hobot.invalid"
const solverOwnerLabel = "io.hobot.solver-owner"

type managedSolver struct{ kind, image, name string }

func managedDependency(endpoint string) (managedSolver, bool) {
	var kind, image string
	switch strings.TrimRight(endpoint, "/") {
	case managedFlareSolverr:
		kind, image = "flaresolverr", "ghcr.io/flaresolverr/flaresolverr:v3.5.0"
	case managedByparr:
		kind, image = "byparr", "ghcr.io/thephaseless/byparr:3.1.1"
	default:
		return managedSolver{}, false
	}
	// Distinct OS users do not share lifecycle ownership on a common daemon.
	sum := sha256.Sum256([]byte(strconv.Itoa(os.Getuid()) + ":" + os.Getenv("HOBOT_SOLVER_NAMESPACE")))
	return managedSolver{kind: kind, image: image, name: fmt.Sprintf("hobot-%x-%s", sum[:6], kind)}, true
}

func dockerCommand(ctx context.Context, args ...string) ([]byte, error) {
	output, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("managed solvers require a working Docker CLI and daemon (%s): %w", args[0], err)
	}
	return output, nil
}

// Published loopback bindings belong to the daemon host. A remote daemon could
// otherwise accidentally direct requests to an unrelated service on this host.
func requireLocalDocker(ctx context.Context) error {
	endpoint := os.Getenv("DOCKER_HOST")
	if endpoint == "" || os.Getenv("DOCKER_CONTEXT") != "" {
		output, err := dockerCommand(ctx, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
		if err != nil {
			return err
		}
		endpoint = strings.TrimSpace(string(output))
	}
	if !strings.HasPrefix(endpoint, "unix://") {
		return errors.New("managed solvers require a local Docker daemon; use explicit endpoints for remote deployments")
	}
	return nil
}

type solverContainer struct {
	ID     string
	Config struct {
		Image  string
		Env    []string
		Labels map[string]string
	}
	State           struct{ Running bool }
	NetworkSettings struct {
		Ports map[string][]struct{ HostIP, HostPort string }
	}
}

func (s managedSolver) inspect(ctx context.Context) (solverContainer, bool, error) {
	var result solverContainer
	if err := requireLocalDocker(ctx); err != nil {
		return result, false, err
	}
	// Listing distinguishes absence from permission, daemon and inspect failures.
	output, err := dockerCommand(ctx, "container", "ls", "-a", "--filter", "name=^/"+s.name+"$", "--format", "{{.ID}}")
	if err != nil {
		return result, false, err
	}
	if strings.TrimSpace(string(output)) == "" {
		return result, false, nil
	}
	output, err = dockerCommand(ctx, "container", "inspect", s.name)
	if err != nil {
		return result, false, err
	}
	var containers []solverContainer
	if err = json.Unmarshal(output, &containers); err != nil || len(containers) != 1 {
		return result, false, errors.New("cannot inspect managed solver")
	}
	result = containers[0]
	if result.Config.Labels[solverOwnerLabel] != s.name || result.Config.Image != s.image {
		return result, false, fmt.Errorf("managed %s container name is occupied by a different owner or image", s.kind)
	}
	return result, true, nil
}

func (s managedSolver) ensure(ctx context.Context) (string, error) {
	release, err := s.lock(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	endpoint, err := s.ensureLocked(ctx)
	if err != nil {
		return "", fmt.Errorf("%s dependency: %w", s.kind, err)
	}
	return endpoint, nil
}

// A per-user advisory lock serializes lifecycle operations across CLI processes.
func (s managedSolver) lock(ctx context.Context) (func(), error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	root = filepath.Join(root, "hobot", "solvers")
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(root, s.name+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		locked, lockErr := trySolverLock(file)
		if lockErr != nil {
			_ = file.Close()
			return nil, lockErr
		}
		if locked {
			return func() { releaseSolverLock(file); _ = file.Close() }, nil
		}
		select {
		case <-ctx.Done():
			_ = file.Close()
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

const solverLogLevel = "LOG_LEVEL=WARNING"

func (s managedSolver) createArgs() []string {
	args := []string{"create", "--name", s.name, "--label", solverOwnerLabel + "=" + s.name,
		"--publish", "127.0.0.1::8191", "--shm-size", "1g", "--security-opt", "no-new-privileges:true", "--cap-drop", "ALL"}
	if s.kind == "flaresolverr" {
		args = append(args, "--env", solverLogLevel)
	}
	return append(args, s.image)
}

// The pinned FlareSolverr logs complete request bodies at INFO.
func (s managedSolver) checkLogging(c solverContainer) error {
	if s.kind != "flaresolverr" {
		return nil
	}
	safe := false
	for _, entry := range c.Config.Env {
		if strings.HasPrefix(entry, "LOG_LEVEL=") {
			if entry != solverLogLevel {
				safe = false
				break
			}
			safe = true
		}
	}
	if !safe {
		return fmt.Errorf("recreate managed container %s with %s before use", s.name, solverLogLevel)
	}
	return nil
}

func (s managedSolver) ensureLocked(ctx context.Context) (string, error) {
	container, exists, err := s.inspect(ctx)
	if err != nil {
		return "", err
	}
	if !exists {
		_, createErr := dockerCommand(ctx, s.createArgs()...)

		// Another Hobot process may win creation. Reinspect and verify ownership.
		container, exists, err = s.inspect(ctx)
		if err != nil {
			return "", err
		}
		if !exists {
			return "", fmt.Errorf("cannot create managed %s: %w", s.kind, createErr)
		}
	}
	if err = s.checkLogging(container); err != nil {
		return "", err
	}
	if !container.State.Running {
		if _, err = dockerCommand(ctx, "start", container.ID); err != nil {
			return "", err
		}
		container, exists, err = s.inspect(ctx)
		if err != nil {
			return "", err
		}
	}
	if !exists {
		return "", errors.New("managed solver disappeared during startup")
	}
	if err = s.checkLogging(container); err != nil {
		return "", err
	}
	bindings := container.NetworkSettings.Ports["8191/tcp"]
	if len(bindings) != 1 || bindings[0].HostIP != "127.0.0.1" {
		return "", errors.New("managed solver requires one loopback port binding")
	}
	port, err := strconv.Atoi(bindings[0].HostPort)
	if err != nil || port < 1 || port > 65535 {
		return "", errors.New("invalid managed solver port")
	}
	endpoint := "http://127.0.0.1:" + strconv.Itoa(port)
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		request, requestErr := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/", nil)
		if requestErr != nil {
			return "", requestErr
		}
		response, requestErr := client.Do(request)
		if requestErr == nil {
			_ = response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 400 {
				return endpoint, nil
			}
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("managed %s readiness: %w", s.kind, ctx.Err())
		case <-ticker.C:
		}
	}
}

func resolveSolverEndpoint(ctx context.Context, endpoint string) (string, error) {
	dependency, managed := managedDependency(endpoint)
	if !managed {
		return endpoint, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	return dependency.ensure(ctx)
}

func solversCommand(args []string) error {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		_, err := fmt.Fprintln(os.Stdout, "Usage: hobot solvers ensure|status|stop\nPrepare, inspect or stop the owned local FlareSolverr and Byparr dependencies")
		return err
	}
	if len(args) != 1 || (args[0] != "ensure" && args[0] != "status" && args[0] != "stop") {
		return errors.New("usage: hobot solvers ensure|status|stop")
	}
	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(signalContext, 6*time.Minute)
	defer cancel()
	for _, alias := range []string{managedFlareSolverr, managedByparr} {
		s, _ := managedDependency(alias)
		if args[0] == "ensure" {
			endpoint, err := s.ensure(ctx)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(os.Stdout, s.kind, endpoint); err != nil {
				return err
			}
			continue
		}
		container, exists, err := s.inspect(ctx)
		if err != nil {
			return err
		}
		if args[0] == "stop" && exists {
			release, lockErr := s.lock(ctx)
			if lockErr != nil {
				return lockErr
			}
			// Keep the lock until verified stop completes (including error paths).
			defer release()
			if _, err = dockerCommand(ctx, "stop", container.ID); err != nil {
				return err
			}
			container, exists, err = s.inspect(ctx)
			if err != nil {
				return err
			}
			if exists && container.State.Running {
				return errors.New("managed solver is still running after stop")
			}
		}
		if _, err := fmt.Fprintf(os.Stdout, "%s installed=%t running=%t\n", s.kind, exists, container.State.Running); err != nil {
			return err
		}
	}
	return nil
}
