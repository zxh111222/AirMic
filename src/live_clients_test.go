package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This opt-in test runs the public site and the actual client protocols.
// It uses an isolated control page, temporary preferences and memory audio.
// Never run it while another copy holds the same tunnel.
func TestLiveCloudClients(t *testing.T) {
	if os.Getenv("AIRMIC_LIVE_CLOUD") != "1" || os.Getenv("AIRMIC_LIVE_CLIENTS") != "1" {
		t.Skip("opt in with tests/cloud-clients.sh on the configured Mac")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(base, "AirMic")
	host := savedCloudHost(profile)
	if host == "" || cloudBinary(profile) == "" {
		t.Fatal("missing local Mac profile or connector")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.Symlink(cloudDir(profile), cloudDir(dir)); err != nil {
		t.Fatal(err)
	}
	s, sink := testServer(t, false)
	h := s.hub
	h.mu.Lock()
	h.hostname, h.configDir, h.fixedHost = "AirMic", dir, host
	h.mu.Unlock()
	control := filepath.Join(dir, "ui.url")
	if err = os.WriteFile(control, []byte(s.url), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		command []string
	}{
		{"Chromium-48k", []string{"node", "tests/cloud-browser.cjs", "chrome"}},
		{"WebKit-16k", []string{"node", "tests/cloud-browser.cjs", "webkit", "--voice"}},
		{"Apple-16k", []string{"./.build/qa/clients/apple-test", "--voice"}},
		{"Android-48k", []string{"java", "-cp", os.Getenv("AIRMIC_JAVA_CLASSPATH"), "app.airmic.mobile.AndroidCloud"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			defer h.toggle("disconnect", false)
			start := sink.frames.Load()
			ctx, cancel := context.WithTimeout(context.Background(), 160*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, test.command[0], test.command[1:]...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "AIRMIC_TEST_ROUTE=test", "AIRMIC_CLOUD_UI="+control)
			if test.command[0] != "node" {
				st := h.state()
				if st.Offline || !st.Remote {
					t.Fatal("browser did not establish a verified tunnel")
				}
				cmd.Stdin = strings.NewReader(st.Link + "\n")
			}
			out, runErr := cmd.CombinedOutput()
			// Report only known result lines. Never print a client exception
			// containing a hostname, a local control URL or a pairing link.
			for _, line := range strings.Split(string(out), "\n") {
				if strings.HasPrefix(line, "PASS ") && !strings.Contains(line, host) && !strings.Contains(line, "://") {
					t.Log(line)
				}
			}
			if runErr != nil {
				t.Fatal("client failed", runErr)
			}
			if frames := sink.frames.Load() - start; frames < 35 {
				t.Fatalf("only %d non-silent blocks reached the in-memory output", frames)
			} else {
				t.Logf("%d non-silent output blocks", frames)
			}
		})
	}
}
