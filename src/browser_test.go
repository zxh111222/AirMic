package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Exercise the embedded UI without writing to a real microphone, changing
// settings, using an existing tunnel, or touching the user's browser profile.
// Browser dependencies are only required when explicitly opting in.
func TestBrowserIsolated(t *testing.T) {
	if os.Getenv("AIRMIC_BROWSER_QA") != "1" {
		t.Skip("requires AIRMIC_BROWSER_QA=1 and the browser test dependencies")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, browser := range []string{"webkit", "chrome"} {
		for _, suite := range [][]string{{"preferences.cjs"}, {"browser.cjs"}, {"browser.cjs", "--https"}, {"browser.cjs", "--native-ui"}} {
			t.Run(browser+"/"+strings.Join(suite, " "), func(t *testing.T) {
				s, sink := testServer(t, false)
				control := filepath.Join(t.TempDir(), "ui.url")
				if err := os.WriteFile(control, []byte(s.url), 0600); err != nil {
					t.Fatal(err)
				}
				args := append([]string{filepath.Join("tests", suite[0]), browser}, suite[1:]...)
				cmd := exec.Command("node", args...)
				cmd.Dir = root
				cmd.Env = append(os.Environ(), "AIRMIC_TEST_UI="+control, "AIRMIC_TEST_PID="+strconv.Itoa(os.Getpid()))
				output, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("%s: %v", output, err)
				}
				if suite[0] == "browser.cjs" && (len(suite) == 1 || suite[1] == "--https") && sink.frames.Load() == 0 {
					t.Fatal("no audio written to isolated output")
				}
			})
		}
	}
}
