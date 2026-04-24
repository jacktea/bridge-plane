package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	sqliteSchemaVersion     = 2
	sqliteRecoveryErrorText = "control plane restarted; runtime state unknown"
)

type SQLiteStore struct {
	db *sql.DB
}

var _ Store = (*MemoryStore)(nil)
var _ Store = (*SQLiteStore)(nil)

func OpenSQLiteStore(path string) (*SQLiteStore, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return nil, errors.New("sqlite path is required")
	}
	if trimmedPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(trimmedPath), 0o755); err != nil {
			return nil, fmt.Errorf("create sqlite directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", trimmedPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	store := &SQLiteStore{db: db}
	if err := store.initialize(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) initialize() error {
	pragmas := []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
	}
	for _, query := range pragmas {
		if _, err := s.db.Exec(query); err != nil {
			return fmt.Errorf("apply sqlite pragma %q: %w", query, err)
		}
	}
	if err := s.migrate(); err != nil {
		return err
	}
	if err := s.recoverRuntimeState(); err != nil {
		return err
	}
	return nil
}

func (s *SQLiteStore) migrate() error {
	version, err := s.userVersion()
	if err != nil {
		return err
	}
	if version > sqliteSchemaVersion {
		return fmt.Errorf("unsupported sqlite schema version %d", version)
	}
	for version < sqliteSchemaVersion {
		switch version {
		case 0:
			if err := s.migrateV0ToV1(); err != nil {
				return err
			}
		case 1:
			if err := s.migrateV1ToV2(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported sqlite schema version %d", version)
		}
		version++
	}
	return nil
}

func (s *SQLiteStore) migrateV0ToV1() error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin sqlite migration: %w", err)
	}
	defer tx.Rollback()

	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password TEXT NOT NULL,
			role TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS connections (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			transport TEXT NOT NULL,
			mode TEXT NOT NULL,
			jump_host TEXT NOT NULL DEFAULT '',
			jump_port INTEGER NOT NULL DEFAULT 0,
			jump_user TEXT NOT NULL DEFAULT '',
			jump_auth_type TEXT NOT NULL DEFAULT '',
			jump_password TEXT NOT NULL DEFAULT '',
			jump_key_path TEXT NOT NULL DEFAULT '',
			jump_secret_id TEXT NOT NULL DEFAULT '',
			jump_private_key TEXT NOT NULL DEFAULT '',
			jump_passphrase TEXT NOT NULL DEFAULT '',
			target_host TEXT NOT NULL,
			target_port INTEGER NOT NULL,
			target_label TEXT NOT NULL DEFAULT '',
			agent_id TEXT NOT NULL,
			local_port INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL,
			last_error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS secrets (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			private_key TEXT NOT NULL DEFAULT '',
			passphrase TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS agents (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			version TEXT NOT NULL,
			advertise_addr TEXT NOT NULL DEFAULT '',
			bind_addr TEXT NOT NULL DEFAULT '',
			labels_json TEXT NOT NULL DEFAULT '{}',
			status TEXT NOT NULL,
			last_seen TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS tasks (
			id TEXT PRIMARY KEY,
			agent_id TEXT NOT NULL,
			type TEXT NOT NULL,
			connection_id TEXT NOT NULL,
			connection_json TEXT NOT NULL,
			status TEXT NOT NULL,
			local_port INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			FOREIGN KEY (connection_id) REFERENCES connections(id)
		)`,
		`CREATE TABLE IF NOT EXISTS audit_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id TEXT NOT NULL,
			action TEXT NOT NULL,
			target TEXT NOT NULL,
			time TEXT NOT NULL
		)`,
		`PRAGMA user_version = 1`,
	}
	for _, stmt := range statements {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("execute sqlite migration: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sqlite migration: %w", err)
	}
	return nil
}

func (s *SQLiteStore) migrateV1ToV2() error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin sqlite migration v1->v2: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`ALTER TABLE connections ADD COLUMN active_local_port INTEGER NOT NULL DEFAULT 0`); err != nil {
		return fmt.Errorf("execute sqlite migration v1->v2: %w", err)
	}
	if _, err := tx.Exec(`PRAGMA user_version = 2`); err != nil {
		return fmt.Errorf("finalize sqlite migration v1->v2: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sqlite migration v1->v2: %w", err)
	}
	return nil
}

func (s *SQLiteStore) userVersion() (int, error) {
	row := s.db.QueryRow("PRAGMA user_version")
	var version int
	if err := row.Scan(&version); err != nil {
		return 0, fmt.Errorf("read sqlite schema version: %w", err)
	}
	return version, nil
}

func (s *SQLiteStore) recoverRuntimeState() error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin sqlite recovery: %w", err)
	}
	defer tx.Rollback()

	now := formatTime(time.Now().UTC())
	if _, err := tx.Exec(
		`UPDATE agents SET status = 'offline', updated_at = ? WHERE status <> 'offline'`,
		now,
	); err != nil {
		return fmt.Errorf("recover sqlite agents: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE tasks
		 SET status = 'error', local_port = 0, error = ?, updated_at = ?
		 WHERE status IN ('pending', 'dispatched', 'running')`,
		sqliteRecoveryErrorText,
		now,
	); err != nil {
		return fmt.Errorf("recover sqlite tasks: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE connections
		 SET status = 'error', active_local_port = 0, last_error = ?, updated_at = ?
		 WHERE status IN ('starting', 'stopping', 'running')`,
		sqliteRecoveryErrorText,
		now,
	); err != nil {
		return fmt.Errorf("recover sqlite connections: %w", err)
	}
	if _, err := tx.Exec(
		`UPDATE connections
		 SET status = 'stopped', updated_at = ?
		 WHERE status = 'created'`,
		now,
	); err != nil {
		return fmt.Errorf("normalize legacy sqlite connection status: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sqlite recovery: %w", err)
	}
	return nil
}

func (s *SQLiteStore) CreateUser(user User) error {
	if user.ID == "" {
		user.ID = NewID("usr")
	}
	_, err := s.db.Exec(
		`INSERT INTO users (id, username, password, role) VALUES (?, ?, ?, ?)`,
		user.ID,
		user.Username,
		user.Password,
		user.Role,
	)
	if err != nil {
		if isSQLiteUniqueError(err) {
			return errors.New("username already exists")
		}
		return err
	}
	return nil
}

func (s *SQLiteStore) GetUserByUsername(username string) (User, bool) {
	row := s.db.QueryRow(`SELECT id, username, password, role FROM users WHERE username = ?`, username)
	return scanUser(row)
}

func (s *SQLiteStore) GetUserByID(id string) (User, bool) {
	row := s.db.QueryRow(`SELECT id, username, password, role FROM users WHERE id = ?`, id)
	return scanUser(row)
}

func (s *SQLiteStore) ListUsers() []User {
	rows, err := s.db.Query(`SELECT id, username, password, role FROM users ORDER BY username ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Username, &user.Password, &user.Role); err != nil {
			return users
		}
		users = append(users, user)
	}
	return users
}

func (s *SQLiteStore) CreateConnection(conn Connection) error {
	if conn.ID == "" {
		conn.ID = NewID("conn")
	}
	now := time.Now().UTC()
	conn.CreatedAt = now
	conn.UpdatedAt = now
	_, err := s.db.Exec(
		`INSERT INTO connections (
			id, name, transport, mode,
			jump_host, jump_port, jump_user, jump_auth_type, jump_password, jump_key_path, jump_secret_id, jump_private_key, jump_passphrase,
			target_host, target_port, target_label,
			agent_id, local_port, active_local_port, status, last_error, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		conn.ID,
		conn.Name,
		conn.Transport,
		conn.Mode,
		conn.Jump.Host,
		conn.Jump.Port,
		conn.Jump.User,
		conn.Jump.AuthType,
		conn.Jump.Password,
		conn.Jump.KeyPath,
		conn.Jump.SecretID,
		conn.Jump.PrivateKey,
		conn.Jump.Passphrase,
		conn.Target.Host,
		conn.Target.Port,
		conn.Target.Label,
		conn.AgentID,
		conn.LocalPort,
		conn.ActiveLocalPort,
		conn.Status,
		conn.LastError,
		formatTime(conn.CreatedAt),
		formatTime(conn.UpdatedAt),
	)
	return err
}

func (s *SQLiteStore) GetConnection(id string) (Connection, bool) {
	row := s.db.QueryRow(connectionSelectSQL+` WHERE id = ?`, id)
	return scanConnection(row)
}

func (s *SQLiteStore) UpdateConnection(conn Connection) error {
	if _, exists := s.GetConnection(conn.ID); !exists {
		return errors.New("connection not found")
	}
	conn.UpdatedAt = time.Now().UTC()
	_, err := s.db.Exec(
		`UPDATE connections SET
			name = ?, transport = ?, mode = ?,
			jump_host = ?, jump_port = ?, jump_user = ?, jump_auth_type = ?, jump_password = ?, jump_key_path = ?, jump_secret_id = ?, jump_private_key = ?, jump_passphrase = ?,
			target_host = ?, target_port = ?, target_label = ?,
			agent_id = ?, local_port = ?, active_local_port = ?, status = ?, last_error = ?, updated_at = ?
		 WHERE id = ?`,
		conn.Name,
		conn.Transport,
		conn.Mode,
		conn.Jump.Host,
		conn.Jump.Port,
		conn.Jump.User,
		conn.Jump.AuthType,
		conn.Jump.Password,
		conn.Jump.KeyPath,
		conn.Jump.SecretID,
		conn.Jump.PrivateKey,
		conn.Jump.Passphrase,
		conn.Target.Host,
		conn.Target.Port,
		conn.Target.Label,
		conn.AgentID,
		conn.LocalPort,
		conn.ActiveLocalPort,
		conn.Status,
		conn.LastError,
		formatTime(conn.UpdatedAt),
		conn.ID,
	)
	return err
}

func (s *SQLiteStore) ListConnections() []Connection {
	rows, err := s.db.Query(connectionSelectSQL + ` ORDER BY created_at DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	connections := make([]Connection, 0)
	for rows.Next() {
		conn, err := scanConnectionRows(rows)
		if err != nil {
			return connections
		}
		connections = append(connections, conn)
	}
	return connections
}

func (s *SQLiteStore) DeleteConnection(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM tasks WHERE connection_id = ?`, id); err != nil {
		return err
	}
	result, err := tx.Exec(`DELETE FROM connections WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New("connection not found")
	}
	return tx.Commit()
}

func (s *SQLiteStore) CreateSecret(secret Secret) error {
	if secret.ID == "" {
		secret.ID = NewID("sec")
	}
	now := time.Now().UTC()
	secret.CreatedAt = now
	secret.UpdatedAt = now
	_, err := s.db.Exec(
		`INSERT INTO secrets (id, name, type, private_key, passphrase, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		secret.ID,
		secret.Name,
		secret.Type,
		secret.PrivateKey,
		secret.Passphrase,
		formatTime(secret.CreatedAt),
		formatTime(secret.UpdatedAt),
	)
	return err
}

func (s *SQLiteStore) GetSecret(id string) (Secret, bool) {
	row := s.db.QueryRow(`SELECT id, name, type, private_key, passphrase, created_at, updated_at FROM secrets WHERE id = ?`, id)
	return scanSecret(row)
}

func (s *SQLiteStore) ListSecrets() []Secret {
	rows, err := s.db.Query(`SELECT id, name, type, private_key, passphrase, created_at, updated_at FROM secrets ORDER BY created_at DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	secrets := make([]Secret, 0)
	for rows.Next() {
		secret, err := scanSecretRows(rows)
		if err != nil {
			return secrets
		}
		secrets = append(secrets, secret)
	}
	return secrets
}

func (s *SQLiteStore) DeleteSecret(id string) error {
	result, err := s.db.Exec(`DELETE FROM secrets WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New("secret not found")
	}
	return nil
}

func (s *SQLiteStore) AppendAudit(entry AuditLog) {
	_, _ = s.db.Exec(
		`INSERT INTO audit_logs (user_id, action, target, time) VALUES (?, ?, ?, ?)`,
		entry.UserID,
		entry.Action,
		entry.Target,
		formatTime(entry.Time),
	)
}

func (s *SQLiteStore) ListAudit() []AuditLog {
	rows, err := s.db.Query(`SELECT user_id, action, target, time FROM audit_logs ORDER BY time DESC, id DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	entries := make([]AuditLog, 0)
	for rows.Next() {
		var entry AuditLog
		var rawTime string
		if err := rows.Scan(&entry.UserID, &entry.Action, &entry.Target, &rawTime); err != nil {
			return entries
		}
		entry.Time = parseTime(rawTime)
		entries = append(entries, entry)
	}
	return entries
}

func (s *SQLiteStore) UpsertAgent(agent Agent) Agent {
	now := time.Now().UTC()
	agent.BindAddr = NormalizeAgentBindAddr(agent.BindAddr)
	agent.AdvertiseAddr = NormalizeAdvertiseAddr(agent.AdvertiseAddr)
	agent.Status = "online"
	agent.LastSeen = now
	agent.UpdatedAt = now
	if agent.ID == "" {
		agent.ID = NewID("agt")
	}
	existing, ok := s.GetAgent(agent.ID)
	if ok {
		agent.CreatedAt = existing.CreatedAt
	} else {
		agent.CreatedAt = now
	}

	labelsJSON, _ := marshalJSON(agent.Labels)
	_, err := s.db.Exec(
		`INSERT INTO agents (
			id, name, version, advertise_addr, bind_addr, labels_json, status, last_seen, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			version = excluded.version,
			advertise_addr = excluded.advertise_addr,
			bind_addr = excluded.bind_addr,
			labels_json = excluded.labels_json,
			status = excluded.status,
			last_seen = excluded.last_seen,
			updated_at = excluded.updated_at`,
		agent.ID,
		agent.Name,
		agent.Version,
		agent.AdvertiseAddr,
		agent.BindAddr,
		labelsJSON,
		agent.Status,
		formatTime(agent.LastSeen),
		formatTime(agent.CreatedAt),
		formatTime(agent.UpdatedAt),
	)
	if err != nil {
		return Agent{}
	}
	return agent
}

func (s *SQLiteStore) HeartbeatAgent(agentID string) (Agent, error) {
	agent, ok := s.GetAgent(agentID)
	if !ok {
		return Agent{}, errors.New("agent not found")
	}
	now := time.Now().UTC()
	agent.LastSeen = now
	agent.UpdatedAt = now
	agent.Status = "online"

	labelsJSON, _ := marshalJSON(agent.Labels)
	_, err := s.db.Exec(
		`UPDATE agents SET
			name = ?, version = ?, advertise_addr = ?, bind_addr = ?, labels_json = ?, status = ?, last_seen = ?, updated_at = ?
		 WHERE id = ?`,
		agent.Name,
		agent.Version,
		agent.AdvertiseAddr,
		agent.BindAddr,
		labelsJSON,
		agent.Status,
		formatTime(agent.LastSeen),
		formatTime(agent.UpdatedAt),
		agent.ID,
	)
	if err != nil {
		return Agent{}, err
	}
	return agent, nil
}

func (s *SQLiteStore) SetAgentStatus(agentID, status string) (Agent, error) {
	agent, ok := s.GetAgent(agentID)
	if !ok {
		return Agent{}, errors.New("agent not found")
	}
	agent.Status = status
	agent.UpdatedAt = time.Now().UTC()

	labelsJSON, _ := marshalJSON(agent.Labels)
	_, err := s.db.Exec(
		`UPDATE agents SET
			name = ?, version = ?, advertise_addr = ?, bind_addr = ?, labels_json = ?, status = ?, last_seen = ?, updated_at = ?
		 WHERE id = ?`,
		agent.Name,
		agent.Version,
		agent.AdvertiseAddr,
		agent.BindAddr,
		labelsJSON,
		agent.Status,
		formatTime(agent.LastSeen),
		formatTime(agent.UpdatedAt),
		agent.ID,
	)
	if err != nil {
		return Agent{}, err
	}
	return agent, nil
}

func (s *SQLiteStore) GetAgent(id string) (Agent, bool) {
	row := s.db.QueryRow(
		`SELECT id, name, version, advertise_addr, bind_addr, labels_json, status, last_seen, created_at, updated_at FROM agents WHERE id = ?`,
		id,
	)
	return scanAgent(row)
}

func (s *SQLiteStore) ListAgents() []Agent {
	rows, err := s.db.Query(`SELECT id, name, version, advertise_addr, bind_addr, labels_json, status, last_seen, created_at, updated_at FROM agents ORDER BY created_at ASC`)
	if err != nil {
		return nil
	}
	defer rows.Close()

	agents := make([]Agent, 0)
	for rows.Next() {
		agent, err := scanAgentRows(rows)
		if err != nil {
			return agents
		}
		agents = append(agents, agent)
	}
	return agents
}

func (s *SQLiteStore) DeleteAgent(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM tasks WHERE agent_id = ?`, id); err != nil {
		return err
	}
	result, err := tx.Exec(`DELETE FROM agents WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New("agent not found")
	}
	return tx.Commit()
}

func (s *SQLiteStore) MarkAgentsOffline(before time.Time) []Agent {
	agents := s.ListAgents()
	offline := make([]Agent, 0)
	for _, agent := range agents {
		if agent.LastSeen.Before(before) && agent.Status != "offline" {
			updated, err := s.SetAgentStatus(agent.ID, "offline")
			if err == nil {
				offline = append(offline, updated)
			}
		}
	}
	sort.Slice(offline, func(i, j int) bool { return offline[i].CreatedAt.Before(offline[j].CreatedAt) })
	return offline
}

func (s *SQLiteStore) CreateTask(task AgentTask) error {
	if task.ID == "" {
		task.ID = NewID("task")
	}
	now := time.Now().UTC()
	task.CreatedAt = now
	task.UpdatedAt = now
	if task.Status == "" {
		task.Status = "pending"
	}
	connectionJSON, err := marshalJSON(task.Connection)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO tasks (id, agent_id, type, connection_id, connection_json, status, local_port, error, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID,
		task.AgentID,
		task.Type,
		task.ConnectionID,
		connectionJSON,
		task.Status,
		task.LocalPort,
		task.Error,
		formatTime(task.CreatedAt),
		formatTime(task.UpdatedAt),
	)
	return err
}

func (s *SQLiteStore) PollPendingTask(agentID string) (AgentTask, bool) {
	tx, err := s.db.Begin()
	if err != nil {
		return AgentTask{}, false
	}
	defer tx.Rollback()

	row := tx.QueryRow(taskSelectSQL+` WHERE agent_id = ? AND status = 'pending' ORDER BY created_at ASC LIMIT 1`, agentID)
	task, ok := scanTask(row)
	if !ok {
		return AgentTask{}, false
	}

	task.Status = "dispatched"
	task.UpdatedAt = time.Now().UTC()
	result, err := tx.Exec(`UPDATE tasks SET status = ?, updated_at = ? WHERE id = ? AND status = 'pending'`, task.Status, formatTime(task.UpdatedAt), task.ID)
	if err != nil {
		return AgentTask{}, false
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return AgentTask{}, false
	}
	if err := tx.Commit(); err != nil {
		return AgentTask{}, false
	}
	return task, true
}

func (s *SQLiteStore) UpdateTaskResult(taskID, status string, localPort int, errMsg string) (AgentTask, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return AgentTask{}, err
	}
	defer tx.Rollback()

	row := tx.QueryRow(taskSelectSQL+` WHERE id = ?`, taskID)
	task, ok := scanTask(row)
	if !ok {
		return AgentTask{}, errors.New("task not found")
	}
	task.Status = status
	task.LocalPort = localPort
	task.Error = errMsg
	task.UpdatedAt = time.Now().UTC()

	if _, err := tx.Exec(
		`UPDATE tasks SET status = ?, local_port = ?, error = ?, updated_at = ? WHERE id = ?`,
		task.Status,
		task.LocalPort,
		task.Error,
		formatTime(task.UpdatedAt),
		task.ID,
	); err != nil {
		return AgentTask{}, err
	}

	conn, ok := scanConnection(tx.QueryRow(connectionSelectSQL+` WHERE id = ?`, task.ConnectionID))
	if ok {
		switch status {
		case "running":
			conn.Status = "running"
			conn.ActiveLocalPort = localPort
			conn.LastError = ""
		case "stopped":
			conn.Status = "stopped"
			conn.ActiveLocalPort = 0
			conn.LastError = ""
		case "error":
			conn.Status = "error"
			conn.ActiveLocalPort = 0
			conn.LastError = errMsg
		}
		conn.UpdatedAt = time.Now().UTC()
		if _, err := tx.Exec(
			`UPDATE connections SET active_local_port = ?, status = ?, last_error = ?, updated_at = ? WHERE id = ?`,
			conn.ActiveLocalPort,
			conn.Status,
			conn.LastError,
			formatTime(conn.UpdatedAt),
			conn.ID,
		); err != nil {
			return AgentTask{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return AgentTask{}, err
	}
	return task, nil
}

func (s *SQLiteStore) GetTask(taskID string) (AgentTask, bool) {
	row := s.db.QueryRow(taskSelectSQL+` WHERE id = ?`, taskID)
	return scanTask(row)
}

const connectionSelectSQL = `SELECT
	id, name, transport, mode,
	jump_host, jump_port, jump_user, jump_auth_type, jump_password, jump_key_path, jump_secret_id, jump_private_key, jump_passphrase,
	target_host, target_port, target_label,
	agent_id, local_port, active_local_port, status, last_error, created_at, updated_at
FROM connections`

const taskSelectSQL = `SELECT id, agent_id, type, connection_id, connection_json, status, local_port, error, created_at, updated_at FROM tasks`

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner) (User, bool) {
	var user User
	if err := row.Scan(&user.ID, &user.Username, &user.Password, &user.Role); err != nil {
		return User{}, false
	}
	return user, true
}

func scanConnection(row scanner) (Connection, bool) {
	conn, err := scanConnectionRows(row)
	if err != nil {
		return Connection{}, false
	}
	return conn, true
}

func scanConnectionRows(row scanner) (Connection, error) {
	var conn Connection
	var createdAt string
	var updatedAt string
	if err := row.Scan(
		&conn.ID,
		&conn.Name,
		&conn.Transport,
		&conn.Mode,
		&conn.Jump.Host,
		&conn.Jump.Port,
		&conn.Jump.User,
		&conn.Jump.AuthType,
		&conn.Jump.Password,
		&conn.Jump.KeyPath,
		&conn.Jump.SecretID,
		&conn.Jump.PrivateKey,
		&conn.Jump.Passphrase,
		&conn.Target.Host,
		&conn.Target.Port,
		&conn.Target.Label,
		&conn.AgentID,
		&conn.LocalPort,
		&conn.ActiveLocalPort,
		&conn.Status,
		&conn.LastError,
		&createdAt,
		&updatedAt,
	); err != nil {
		return Connection{}, err
	}
	conn.CreatedAt = parseTime(createdAt)
	conn.UpdatedAt = parseTime(updatedAt)
	return conn, nil
}

func scanSecret(row scanner) (Secret, bool) {
	secret, err := scanSecretRows(row)
	if err != nil {
		return Secret{}, false
	}
	return secret, true
}

func scanSecretRows(row scanner) (Secret, error) {
	var secret Secret
	var createdAt string
	var updatedAt string
	if err := row.Scan(&secret.ID, &secret.Name, &secret.Type, &secret.PrivateKey, &secret.Passphrase, &createdAt, &updatedAt); err != nil {
		return Secret{}, err
	}
	secret.CreatedAt = parseTime(createdAt)
	secret.UpdatedAt = parseTime(updatedAt)
	return secret, nil
}

func scanAgent(row scanner) (Agent, bool) {
	agent, err := scanAgentRows(row)
	if err != nil {
		return Agent{}, false
	}
	return agent, true
}

func scanAgentRows(row scanner) (Agent, error) {
	var agent Agent
	var labelsJSON string
	var lastSeen string
	var createdAt string
	var updatedAt string
	if err := row.Scan(
		&agent.ID,
		&agent.Name,
		&agent.Version,
		&agent.AdvertiseAddr,
		&agent.BindAddr,
		&labelsJSON,
		&agent.Status,
		&lastSeen,
		&createdAt,
		&updatedAt,
	); err != nil {
		return Agent{}, err
	}
	if labelsJSON != "" {
		_ = json.Unmarshal([]byte(labelsJSON), &agent.Labels)
		if len(agent.Labels) == 0 {
			agent.Labels = nil
		}
	}
	agent.LastSeen = parseTime(lastSeen)
	agent.CreatedAt = parseTime(createdAt)
	agent.UpdatedAt = parseTime(updatedAt)
	return agent, nil
}

func scanTask(row scanner) (AgentTask, bool) {
	var task AgentTask
	var connectionJSON string
	var createdAt string
	var updatedAt string
	if err := row.Scan(&task.ID, &task.AgentID, &task.Type, &task.ConnectionID, &connectionJSON, &task.Status, &task.LocalPort, &task.Error, &createdAt, &updatedAt); err != nil {
		return AgentTask{}, false
	}
	if connectionJSON != "" {
		_ = json.Unmarshal([]byte(connectionJSON), &task.Connection)
	}
	task.CreatedAt = parseTime(createdAt)
	task.UpdatedAt = parseTime(updatedAt)
	return task, true
}

func marshalJSON(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed.UTC()
}

func isSQLiteUniqueError(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "unique")
}
