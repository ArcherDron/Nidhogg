package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAgentBuildAccessAndConfiguration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake cargo script requires a POSIX shell")
	}
	s := testServer(t)
	owner := loginCookie(t, s, "nora@nidhogg.local")
	other := loginCookie(t, s, "mika@nidhogg.local")
	listener := decode[Listener](t, callAPI(t, s, owner, "POST", "/listeners", map[string]any{
		"name": "Build test", "protocol": "https", "port": 8443, "publicHost": "host.example",
		"parameters": map[string]any{"key": "test-key"},
	}, ""), http.StatusCreated)
	source := t.TempDir()
	script := filepath.Join(source, "fake-cargo")
	// Record only the build configuration; emit a small stand-in PE for the API test.
	fakeCargo := "#!/bin/sh\ncp \"$NIDHOGG_LISTENER_CONFIG\" captured.json\nprintf '%s\\n' \"$@\" > build-args.txt\nmkdir -p \"$CARGO_TARGET_DIR/x86_64-pc-windows-msvc/debug\"\nprintf 'MZfixture' > \"$CARGO_TARGET_DIR/x86_64-pc-windows-msvc/debug/fixture.exe\"\n"
	if err := os.WriteFile(script, []byte(fakeCargo), 0700); err != nil {
		t.Fatal(err)
	}
	s.config.AgentSourcePath, s.config.AgentBinaryName = source, "fixture"
	s.config.AgentBuildFeatures = "panel,https"
	s.config.MSVCWineLinker, s.config.CargoPath = "/trusted/linker", script
	path := "/listeners/" + listener.ID + "/agent-build"
	expectCode(t, callAPI(t, s, nil, "POST", path, nil, ""), http.StatusUnauthorized)
	expectCode(t, callAPI(t, s, other, "POST", path, nil, ""), http.StatusNotFound)
	result := callAPI(t, s, owner, "POST", path, nil, "")
	expectCode(t, result, http.StatusOK)
	if result.Body.String() != "MZfixture" || !strings.Contains(result.Header().Get("Content-Disposition"), "fixture.exe") {
		t.Fatalf("unexpected artifact response: %q, %q", result.Body.String(), result.Header().Get("Content-Disposition"))
	}
	data, err := os.ReadFile(filepath.Join(source, "captured.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config agentBuildConfig
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	if config.ListenerID != listener.ID || config.PublicHost != "host.example" || config.Port != 8443 || config.Parameters["key"] != "test-key" {
		t.Fatalf("incorrect build config: %+v", config)
	}
	args, err := os.ReadFile(filepath.Join(source, "build-args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "--features\npanel,https\n") {
		t.Fatalf("Cargo build features not passed: %q", args)
	}
}

func TestAgentBuildRequiresConfiguration(t *testing.T) {
	s := testServer(t)
	owner := loginCookie(t, s, "nora@nidhogg.local")
	listener := decode[Listener](t, callAPI(t, s, owner, "POST", "/listeners", map[string]any{
		"name": "Build unavailable", "protocol": "https", "port": 8443,
	}, ""), http.StatusCreated)
	expectCode(t, callAPI(t, s, owner, "POST", "/listeners/"+listener.ID+"/agent-build", nil, ""), http.StatusServiceUnavailable)
}
