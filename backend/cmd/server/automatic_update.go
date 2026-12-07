package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func automaticUpdateUnavailable(cfg *config.Config, goos, buildType, invocationID string, container bool) string {
	switch {
	case cfg.Cluster.Enabled || cfg.Cluster.HAEnabled:
		return "cluster updates require a coordinated rollout"
	case container:
		return "container installations update by replacing the image"
	case goos != "linux" || invocationID == "":
		return "automatic restart requires a Linux systemd service with Restart=always"
	case buildType != "release":
		return "automatic updates require a release binary"
	default:
		return ""
	}
}

func runningInContainer() bool {
	if os.Getenv("container") != "" {
		return true
	}
	for _, path := range []string{"/.dockerenv", "/run/.containerenv", "/run/systemd/container"} {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

// runAutomaticUpdates returns before cancellation only after successfully
// staging a new binary. The caller then drains HTTP and returns to systemd.
func runAutomaticUpdates(ctx context.Context, updater *service.UpdateService, locks *service.SystemOperationLockService) {
	timer := time.NewTimer(5 * time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		version, err := tryAutomaticUpdate(ctx, updater, locks)
		switch {
		case err == nil:
			log.Printf("Installed automatic WeiLai update %s; shutting down for systemd restart", version)
			return
		case errors.Is(err, service.ErrUpdateRestartRequired):
			log.Print("Automatic updates paused until the staged system update is restarted")
			<-ctx.Done()
			return
		case ctx.Err() != nil:
			return
		case !errors.Is(err, service.ErrNoUpdateAvailable) && !errors.Is(err, service.ErrSystemOperationBusy):
			log.Printf("Automatic update failed: %v", err)
		}
		timer.Reset(time.Hour)
	}
}

func tryAutomaticUpdate(ctx context.Context, updater *service.UpdateService, locks *service.SystemOperationLockService) (version string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	lock, err := locks.Acquire(ctx, "auto-update")
	if err != nil {
		return "", err
	}
	defer func() {
		releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer releaseCancel()
		if releaseErr := locks.Release(releaseCtx, lock, err == nil || errors.Is(err, service.ErrNoUpdateAvailable), "AUTOMATIC_UPDATE_FAILED"); releaseErr != nil {
			log.Printf("Failed to release automatic update lock: %v", releaseErr)
		}
	}()
	return updater.InstallAutomaticUpdate(ctx)
}
