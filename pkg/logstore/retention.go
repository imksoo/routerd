// SPDX-License-Identifier: BSD-3-Clause

package logstore

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type RetentionTarget struct {
	File         string
	Retention    time.Duration
	Signals      []string
	BeforeDelete func(context.Context, string, []map[string]any) error
}

// RetentionTable describes an operational-log table. State tables are
// intentionally absent: LogRetention must never prune data required to run
// the router.
type RetentionTable struct {
	Signal string
	Name   string
	Column string
	Kind   string
}

const (
	RetentionSignalEvents           = "events"
	RetentionSignalAccessLogs       = "accessLogs"
	RetentionSignalPluginRuns       = "pluginRuns"
	RetentionSignalDNSQueries       = "dnsQueries"
	RetentionSignalTrafficFlows     = "trafficFlows"
	RetentionSignalFirewallEvents   = "firewallEvents"
	RetentionSignalDHCPFingerprints = "dhcpFingerprints"
)

var retentionTablesBySignal = map[string][]RetentionTable{
	RetentionSignalEvents:           {{Name: "events", Column: "created_at", Kind: "rfc3339"}},
	RetentionSignalAccessLogs:       {{Name: "access_logs", Column: "ts", Kind: "rfc3339"}},
	RetentionSignalPluginRuns:       {{Name: "plugin_runs", Column: "started_at", Kind: "rfc3339"}},
	RetentionSignalDNSQueries:       {{Name: "dns_queries", Column: "ts", Kind: "unix_ns"}},
	RetentionSignalTrafficFlows:     {{Name: "flows", Column: "ts_started", Kind: "unix_ns"}},
	RetentionSignalFirewallEvents:   {{Name: "firewall_logs", Column: "ts", Kind: "unix_ns"}},
	RetentionSignalDHCPFingerprints: {{Name: "dhcp_fingerprint", Column: "observed_at", Kind: "unix_ns"}},
}

// RetentionTables returns the registered tables for signals.
func RetentionTables(signals []string) []RetentionTable {
	seen := map[string]bool{}
	var out []RetentionTable
	for _, signal := range signals {
		for _, table := range retentionTablesBySignal[signal] {
			table.Signal = signal
			if !seen[table.Name] {
				seen[table.Name] = true
				out = append(out, table)
			}
		}
	}
	return out
}

type RetentionResult struct {
	File    string `json:"file"`
	Deleted int64  `json:"deleted"`
	Skipped bool   `json:"skipped,omitempty"`
}

func ApplyRetention(ctx context.Context, target RetentionTarget, incrementalVacuum bool) (RetentionResult, error) {
	result := RetentionResult{File: target.File}
	if target.File == "" || target.Retention <= 0 {
		result.Skipped = true
		return result, nil
	}
	if _, err := os.Stat(target.File); err != nil {
		if os.IsNotExist(err) {
			result.Skipped = true
			return result, nil
		}
		return result, err
	}
	db, err := sql.Open("sqlite", target.File)
	if err != nil {
		return result, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `PRAGMA busy_timeout = 5000;`); err != nil {
		return result, err
	}
	cutoff := time.Now().Add(-target.Retention).UTC()
	deleted, err := deleteExpired(ctx, db, cutoff, RetentionTables(target.Signals), target.BeforeDelete)
	result.Deleted = deleted
	if err != nil {
		return result, err
	}
	if incrementalVacuum {
		if err := vacuumAfterRetention(ctx, db); err != nil {
			return result, err
		}
	}
	return result, nil
}

func vacuumAfterRetention(ctx context.Context, db *sql.DB) error {
	_, _ = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE);`)

	freelistPages := int64(0)
	if err := db.QueryRowContext(ctx, `PRAGMA freelist_count;`).Scan(&freelistPages); err != nil {
		return err
	}
	if freelistPages == 0 {
		return nil
	}

	autoVacuum := 0
	if err := db.QueryRowContext(ctx, `PRAGMA auto_vacuum;`).Scan(&autoVacuum); err != nil {
		return err
	}
	if autoVacuum == 0 {
		if _, err := db.ExecContext(ctx, `VACUUM;`); err != nil {
			return err
		}
	} else {
		if _, err := db.ExecContext(ctx, `PRAGMA incremental_vacuum;`); err != nil {
			return err
		}
	}
	_, _ = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE);`)
	return nil
}

func deleteExpired(ctx context.Context, db *sql.DB, cutoff time.Time, tables []RetentionTable, beforeDelete func(context.Context, string, []map[string]any) error) (int64, error) {
	var total int64
	for _, table := range tables {
		var exists bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name=?)", table.Name).Scan(&exists); err != nil {
			return total, err
		}
		if !exists {
			continue
		}
		cutoffValue := any(cutoff.UnixNano())
		if table.Kind == "rfc3339" {
			cutoffValue = cutoff.Format(time.RFC3339Nano)
		}
		query := " FROM " + table.Name + " WHERE " + table.Column + " < ?"
		var deleted int64
		var err error
		if beforeDelete != nil {
			deleted, err = archiveExpired(ctx, db, table, cutoffValue, beforeDelete)
		} else {
			var result sql.Result
			result, err = db.ExecContext(ctx, "DELETE"+query, cutoffValue)
			if err == nil {
				deleted, err = result.RowsAffected()
			}
		}
		total += deleted
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func archiveExpired(ctx context.Context, db *sql.DB, table RetentionTable, cutoff any, emit func(context.Context, string, []map[string]any) error) (int64, error) {
	var end sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT max(rowid) FROM "+table.Name).Scan(&end); err != nil || !end.Valid {
		return 0, err
	}
	var total int64
	var lastRowID *int64
	query := "SELECT rowid, * FROM " + table.Name + " NOT INDEXED WHERE " + table.Column + " < ? AND rowid <= ?"
	for {
		columns, batch, err := readArchiveBatch(ctx, db, query, cutoff, end.Int64, lastRowID)
		if err != nil || len(batch) == 0 {
			return total, err
		}
		records := make([]map[string]any, 0, len(batch))
		for _, row := range batch {
			record := make(map[string]any, len(columns))
			for i, column := range columns {
				value := row[i+1]
				if bytes, ok := value.([]byte); ok {
					value = string(bytes)
				}
				record[column] = value
			}
			records = append(records, record)
		}
		if err := emit(ctx, table.Signal, records); err != nil {
			return total, err
		}
		deleted, err := deleteArchivedBatch(ctx, db, table.Name, columns, batch)
		if err != nil {
			return total, err
		}
		total += deleted
		id := batch[len(batch)-1][0].(int64)
		lastRowID = &id
	}
}

func readArchiveBatch(ctx context.Context, db *sql.DB, query string, cutoff any, end int64, lastRowID *int64) ([]string, [][]any, error) {
	args := []any{cutoff, end}
	if lastRowID != nil {
		query += " AND rowid > ?"
		args = append(args, *lastRowID)
	}
	rows, err := db.QueryContext(ctx, query+" ORDER BY rowid LIMIT 128", args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	var batch [][]any
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, nil, err
		}
		batch = append(batch, values)
	}
	return columns[1:], batch, rows.Err()
}

// Do not hold a SQLite write lock during archive I/O. A row changed after
// the read must stay in the database, even when its timestamp still qualifies.
func deleteArchivedBatch(ctx context.Context, db *sql.DB, table string, columns []string, batch [][]any) (int64, error) {
	var query strings.Builder
	query.WriteString("DELETE FROM " + table + " WHERE rowid = ?")
	for _, column := range columns {
		query.WriteString(" AND \"" + strings.ReplaceAll(column, "\"", "\"\"") + "\" COLLATE BINARY IS ?")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, query.String())
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	var deleted int64
	for _, row := range batch {
		result, err := stmt.ExecContext(ctx, row...)
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		deleted += n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return deleted, nil
}

func ParseRetention(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if strings.HasSuffix(value, "d") {
		const day = 24 * time.Hour
		const maxDays = math.MaxInt64 / int64(day)
		days, err := strconv.ParseInt(strings.TrimSuffix(value, "d"), 10, 64)
		if err != nil {
			return 0, err
		}
		if days < -maxDays || days > maxDays {
			return 0, fmt.Errorf("duration %q: %w", value, strconv.ErrRange)
		}
		return time.Duration(days) * day, nil
	}
	return time.ParseDuration(value)
}
