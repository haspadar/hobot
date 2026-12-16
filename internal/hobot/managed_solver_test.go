package hobot

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedDependencyIdentity(t *testing.T) {
	flare, ok := managedDependency(managedFlareSolverr)
	if !ok {
		t.Fatal("FlareSolverr is not managed")
	}
	byparr, ok := managedDependency(managedByparr)
	if !ok || flare.name == byparr.name || flare.image == byparr.image {
		t.Fatal("solver identities must be independent")
	}
}

func TestExternalSolverDoesNotNeedDocker(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, endpoint := range []string{"", "http://127.0.0.1:8191", "http://custom.invalid:8192"} {
		got, err := resolveSolverEndpoint(context.Background(), endpoint)
		if err != nil || got != endpoint {
			t.Fatalf("got %q, %v", got, err)
		}
	}
}

func TestManagedSolverRequiresDocker(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := resolveSolverEndpoint(context.Background(), managedByparr); err == nil {
		t.Fatal("missing Docker must fail")
	}
}

func TestManagedSolverRefusesContainerCollision(t *testing.T) {
	for _, kind := range []string{"owner", "image", "binding"} {
		t.Run(kind, func(t *testing.T) {
			dependency, _ := managedDependency(managedByparr)
			container := solverContainer{ID: "owned-id"}
			container.Config.Image = dependency.image
			container.Config.Labels = map[string]string{solverOwnerLabel: dependency.name}
			container.State.Running = true
			switch kind {
			case "owner":
				container.Config.Labels[solverOwnerLabel] = "someone-else"
			case "image":
				container.Config.Image = "different-image"
			}
			data, err := json.Marshal([]solverContainer{container})
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			script := "#!/bin/sh\nif [ \"$1\" = context ]; then echo unix:///fixture.sock; exit 0; fi\ncase \"$2\" in\nls) echo owned-id;;\ninspect) echo '" + string(data) + "';;\n*) exit 42;;\nesac\n"
			if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir)
			t.Setenv("DOCKER_HOST", "")
			t.Setenv("DOCKER_CONTEXT", "")
			_, err = dependency.ensure(context.Background())
			expected := "occupied"
			if kind == "binding" {
				expected = "loopback port binding"
			}
			if err == nil || !strings.Contains(err.Error(), expected) {
				t.Fatalf("expected %s refusal, got %v", expected, err)
			}
		})
	}
}

func TestManagedSolverRejectsRemoteDocker(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://remote.invalid:2376")
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("PATH", t.TempDir())
	_, err := resolveSolverEndpoint(context.Background(), managedByparr)
	if err == nil || !strings.Contains(err.Error(), "local Docker daemon") {
		t.Fatalf("remote daemon must fail before commands: %v", err)
	}
}
