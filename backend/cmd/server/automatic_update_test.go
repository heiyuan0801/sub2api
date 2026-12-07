package main

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

func TestAutomaticUpdateAvailability(t *testing.T) {
	tests := []struct {
		name         string
		goos         string
		buildType    string
		invocationID string
		container    bool
		cluster      config.ClusterConfig
		available    bool
	}{
		{name: "standalone systemd release", goos: "linux", buildType: "release", invocationID: "id", available: true},
		{name: "unsupervised process", goos: "linux", buildType: "release"},
		{name: "systemd container", goos: "linux", buildType: "release", invocationID: "id", container: true},
		{name: "source build", goos: "linux", buildType: "source", invocationID: "id"},
		{name: "macOS release", goos: "darwin", buildType: "release", invocationID: "id"},
		{name: "cluster primary", goos: "linux", buildType: "release", invocationID: "id", cluster: config.ClusterConfig{Enabled: true, Role: "primary"}},
		{name: "HA worker", goos: "linux", buildType: "release", invocationID: "id", cluster: config.ClusterConfig{Enabled: true, HAEnabled: true, Role: "worker"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{Cluster: tt.cluster}
			reason := automaticUpdateUnavailable(cfg, tt.goos, tt.buildType, tt.invocationID, tt.container)
			if (reason == "") != tt.available {
				t.Fatalf("available = %v, want %v (reason %q)", reason == "", tt.available, reason)
			}
		})
	}
}
