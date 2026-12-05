package server

import (
	"fmt"
	"log/slog"

	"github.com/this-is-tobi/quorum-platform/internal/admin"
	"github.com/this-is-tobi/quorum-platform/internal/config"
)

// choicesSource is what the platform's choices are read from: the settings, the certificate served now, the
// database, the releases held and the counters. The admin page reads them again at each request, and the start
// log reads them once.
func choicesSource(cfg config.Config, deps Deps) admin.Source {
	return admin.Source{Config: cfg, Leaf: deps.Leaf, Store: deps.Store, Contracts: deps.Contracts, Metrics: deps.Metrics}
}

// logChoices says what the platform chose, one record each, as the start of a run: what a person reads to know
// how this one is set up. The role and the address are the server's own, and the rest is admin's lines, which
// the admin page draws too.
func logChoices(logger *slog.Logger, cfg config.Config, choices admin.Choices) {
	if cfg.Role != "" {
		logger.Info("choice", "line", "role: "+cfg.Role)
	}
	logger.Info("choice", "line", fmt.Sprintf("address: the app on %s, opened at %s; probes and metrics on %s, never routed", cfg.Listen, cfg.PublicURL, cfg.InternalListen))
	for _, line := range admin.ChoiceLines(choices) {
		logger.Info("choice", "line", line)
	}
}
