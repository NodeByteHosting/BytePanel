package admin

import (
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"

	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/updates"
)

type SystemInfo struct {
	Version     string
	Queue       string
	Cache       string
	Mail        string
	Debug       bool
	Environment string
	Updates     *updates.Checker
}

func (h *Handlers) WithSystem(info SystemInfo) *Handlers {
	h.system = info
	return h
}

func buildCommit() any {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return nil
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && s.Value != "" {
			return s.Value
		}
	}
	return nil
}

func (h *Handlers) presentSystem(r *http.Request, refresh bool) (phpstr.OrderedObject, error) {
	ctx := r.Context()
	version := h.system.Version
	if version == "" {
		version = "development"
	}
	var latestVersion, latestCommit, latestURL any
	ahead := false
	if h.system.Updates != nil {
		latest, err := h.system.Updates.Latest(ctx, version, refresh)
		if err != nil {
			h.log.Warn("checking for updates", "error", err)
		}
		if latest != nil {
			latestVersion, latestCommit, latestURL = latest.Version, latest.Commit.SHA, latest.URL
			ahead = updates.Newer(latest.Version, version)
		}
	}
	var dbVersion string
	if err := h.db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&dbVersion); err != nil {
		dbVersion = ""
	}
	return phpstr.OrderedObject{
		{Key: "version", Value: version},
		{Key: "commit", Value: buildCommit()},
		{Key: "latest_version", Value: latestVersion},
		{Key: "latest_commit", Value: latestCommit},
		{Key: "latest_url", Value: latestURL},
		{Key: "upstream_ahead", Value: ahead},
		{Key: "environment", Value: phpstr.OrderedObject{
			{Key: "go", Value: runtime.Version()},
			{Key: "database", Value: strings.TrimSpace("mysql " + dbVersion)},
			{Key: "queue", Value: h.system.Queue},
			{Key: "cache", Value: h.system.Cache},
			{Key: "mail", Value: h.system.Mail},
			{Key: "timezone", Value: h.location.String()},
			{Key: "debug", Value: h.system.Debug},
			{Key: "environment", Value: h.system.Environment},
		}},
	}, nil
}

func (h *Handlers) System(w http.ResponseWriter, r *http.Request) {
	if !authorize(w, r, "admin.updates.update") {
		return
	}
	body, err := h.presentSystem(r, r.Method == http.MethodPost)
	if err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: body}})
}
