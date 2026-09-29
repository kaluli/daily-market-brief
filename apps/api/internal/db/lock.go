package db

import (
	"context"
	"time"
)

// SimulationLockKey identifies the advisory lock that guards anything writing
// simulated trading state (cmd/simulate, cmd/rewind-agents).
const SimulationLockKey = "daily-market-brief:simulation"

// AcquireSimulationLock takes a session-level Postgres advisory lock so that
// only one process at a time can run a simulation against a database — from
// this machine or any other. Two concurrent runs are the worst failure mode
// the simulation has: neither is idempotent, so they duplicate each other's
// trades and skew every portfolio (this actually happened: May 2026 was run
// twice and 05-01..05-21 ended up with doubled trades).
//
// It returns ok=false (no error) when another process already holds the lock,
// so callers can fail fast with an explanatory message instead of corrupting
// state. The lock lives on a dedicated connection and is session-scoped: it is
// released automatically when that connection dies, including on SIGKILL, so
// a crashed run never leaves a stale lock behind.
//
// The returned release function is safe to call more than once, and is a no-op
// if ok is false.
func (db *DB) AcquireSimulationLock(ctx context.Context, key string) (release func(), ok bool, err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	var acquired bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, key).Scan(&acquired); err != nil {
		conn.Close()
		return nil, false, err
	}
	if !acquired {
		conn.Close()
		return func() {}, false, nil
	}
	released := false
	return func() {
		if released {
			return
		}
		released = true
		// Unlock on a background context: the caller's ctx may already be
		// cancelled (e.g. Ctrl+C) and the unlock still has to run.
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, key)
		conn.Close()
	}, true, nil
}

// HoldingSimulationLock reports whether some session currently holds the
// simulation lock, for diagnostics ("who else is writing?"). It never takes
// the lock itself.
func (db *DB) HoldingSimulationLock(ctx context.Context, key string) (bool, error) {
	var held bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND objid = hashtext($1)::oid
		)
	`, key).Scan(&held)
	return held, err
}
