package main

import (
	"os"
	"testing"
)

func TestHardware(t *testing.T) {
	id := os.Getenv("AIRMIC_TEST_ROUTE")
	if id == "" {
		t.Skip("Set AIRMIC_TEST_ROUTE to a known virtual loopback UID to send a short test tone")
	}
	t.Logf("Devices %+v", routes())
	amp, err := checkRoute(id)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Received pilot amplitude %.6f", amp)
}
