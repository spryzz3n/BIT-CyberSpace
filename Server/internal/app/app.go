// Package app defines the application's explicitly injected dependencies.
package app

import (
	"context"
	"errors"

	"github.com/G6kco/CyberSpace/internal/assessments"
	"github.com/G6kco/CyberSpace/internal/auth"
	"github.com/G6kco/CyberSpace/internal/builds"
	"github.com/G6kco/CyberSpace/internal/config"
	"github.com/G6kco/CyberSpace/internal/labs"
	"github.com/G6kco/CyberSpace/internal/levels"
	"github.com/G6kco/CyberSpace/internal/materials"
	"github.com/G6kco/CyberSpace/internal/users"
	"go.uber.org/zap"
)

// Database is the database behavior required by the application today.
// Add query methods here as repositories are introduced. Keeping this as an
// interface lets tests provide a small fake instead of relying on global state.
type Database interface {
	PingContext(context.Context) error
}

// App contains the process-wide dependencies passed into application layers.
type App struct {
	Config *config.Config
	DB     Database
	Logger *zap.Logger
	Auth   *auth.GoogleLogin
	// Assessments is set by main once the answer key and lab engine exist.
	Assessments *assessments.Service
	// Levels is the administrators' level builder, set by main.
	Levels *levels.Service
	// Builds makes lab images from uploaded archives, set by main.
	Builds *builds.Service
	// Labs shows administrators the labs and their output, set by main.
	Labs *labs.Monitor
	// Users creates student and administrator accounts, set by main.
	Users *users.Service
	// Materials is the learning library, set by main.
	Materials *materials.Service
}

// New creates a dependency container and rejects incomplete startup wiring.
func New(cfg *config.Config, db Database, logger *zap.Logger) (*App, error) {
	switch {
	case cfg == nil:
		return nil, errors.New("application config is required")
	case db == nil:
		return nil, errors.New("application database is required")
	case logger == nil:
		return nil, errors.New("application logger is required")
	default:
		return &App{
			Config: cfg,
			DB:     db,
			Logger: logger,
		}, nil
	}
}
