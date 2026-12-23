package labs

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"
)

const (
	logSuffix     = ".log.gz"
	logTempPrefix = ".lab-log-"
	// staleTempAge is far longer than any save takes, so an unfinished file
	// this old was left by a crash.
	staleTempAge = time.Hour
)

// LogStore keeps the output of removed lab containers as compressed files on
// the host. The output may hold flags or student input, so only the service's
// user and group can read it.
type LogStore struct {
	dir       string
	retention time.Duration
	logger    *zap.Logger
}

func NewLogStore(dir string, retention time.Duration, logger *zap.Logger) *LogStore {
	return &LogStore{dir: dir, retention: retention, logger: logger}
}

// Save stores what write produces as the log of the named container. The
// creation time tells apart containers that reuse a name after a retry, and
// saving one container twice replaces its file. A container that printed
// nothing gets no file.
func (s *LogStore) Save(container string, created time.Time, write func(io.Writer) error) (err error) {
	if err := os.MkdirAll(s.dir, 0o750); err != nil {
		return err
	}
	// Written to a temporary name first, so a failed save never leaves a
	// partial log or damages an earlier one.
	temp, err := os.CreateTemp(s.dir, logTempPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name()) // no-op once renamed

	compressed := gzip.NewWriter(temp)
	counted := &countingWriter{w: compressed}
	err = errors.Join(write(counted), compressed.Close(), temp.Chmod(0o640), temp.Close())
	if err != nil {
		return fmt.Errorf("write log of %s: %w", container, err)
	}
	if counted.n == 0 {
		return nil
	}
	return os.Rename(temp.Name(), filepath.Join(s.dir, logFileName(container, created)))
}

// logFileName turns "cyberspace-lab-7" into "lab-7-20261223T101500Z.log.gz".
func logFileName(container string, created time.Time) string {
	name := strings.TrimPrefix(filepath.Base(container), "cyberspace-")
	return name + "-" + created.UTC().Format("20060102T150405Z") + logSuffix
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// Run deletes expired logs now and then every interval until ctx is
// cancelled. It blocks, so callers start it in its own goroutine.
func (s *LogStore) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		deleted, err := s.DeleteExpired(time.Now())
		if err != nil {
			s.logger.Error("Deleting old lab logs failed", zap.Error(err))
		}
		if deleted > 0 {
			s.logger.Info("Deleted old lab logs", zap.Int("files", deleted))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// DeleteExpired removes logs saved longer ago than the retention period, and
// temporary files left by a crash. Any other file is left alone.
func (s *LogStore) DeleteExpired(now time.Time) (int, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil // nothing saved yet
	}
	if err != nil {
		return 0, err
	}

	deleted := 0
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		var maxAge time.Duration
		switch {
		case !entry.Type().IsRegular():
			continue
		case strings.HasPrefix(name, "lab-") && strings.HasSuffix(name, logSuffix):
			maxAge = s.retention
		case strings.HasPrefix(name, logTempPrefix):
			maxAge = staleTempAge
		default:
			continue
		}
		info, err := entry.Info()
		if err == nil && now.Sub(info.ModTime()) <= maxAge {
			continue
		}
		if err == nil {
			err = os.Remove(filepath.Join(s.dir, name))
		}
		switch {
		case err == nil:
			deleted++
		case !errors.Is(err, os.ErrNotExist): // a finished save renames its file
			errs = append(errs, err)
		}
	}
	return deleted, errors.Join(errs...)
}
