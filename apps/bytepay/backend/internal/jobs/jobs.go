package jobs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const staleAfter = 15 * time.Minute

type Handler func(ctx context.Context, payload json.RawMessage) error

type registration struct {
	display string
	handler Handler
}

type Queue struct {
	db       *sql.DB
	location *time.Location
	log      *slog.Logger
	sync     bool
	mu       sync.RWMutex
	handlers map[string]registration
	wake     chan struct{}
}

func New(db *sql.DB, location *time.Location, log *slog.Logger, synchronous bool) *Queue {
	return &Queue{db: db, location: location, log: log, sync: synchronous, handlers: map[string]registration{}, wake: make(chan struct{}, 1)}
}

func (q *Queue) Register(kind, display string, h Handler) {
	q.mu.Lock()
	q.handlers[kind] = registration{display: display, handler: h}
	q.mu.Unlock()
}

func (q *Queue) now() time.Time {
	return time.Now().In(q.location).Truncate(time.Second)
}

func (q *Queue) Dispatch(ctx context.Context, kind string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if q.sync {
		q.execute(context.WithoutCancel(ctx), kind, raw)
		return nil
	}
	now := q.now()
	if _, err := q.db.ExecContext(ctx, `INSERT INTO bytepay_jobs (kind, payload, attempts, available_at, created_at) VALUES (?, ?, 0, ?, ?)`, kind, string(raw), now, now); err != nil {
		return err
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return nil
}

func (q *Queue) execute(ctx context.Context, kind string, payload json.RawMessage) {
	q.mu.RLock()
	reg, ok := q.handlers[kind]
	q.mu.RUnlock()
	if !ok {
		q.fail(ctx, kind, kind, payload, fmt.Errorf("no handler registered for job %q", kind))
		return
	}
	err := func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("job panicked: %v", p)
			}
		}()
		return reg.handler(ctx, payload)
	}()
	if err != nil {
		q.fail(ctx, kind, reg.display, payload, err)
	}
}

func uuid() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func (q *Queue) fail(ctx context.Context, kind, display string, payload json.RawMessage, cause error) {
	id := uuid()
	q.log.Error("job failed", "job", display, "uuid", id, "error", cause)
	record, _ := json.Marshal(map[string]any{"uuid": id, "displayName": display, "job": "bytepay:" + kind, "data": payload, "maxTries": 1})
	if _, err := q.db.ExecContext(ctx, `INSERT INTO failed_jobs (uuid, connection, queue, payload, exception, failed_at) VALUES (?, 'bytepay', 'default', ?, ?, ?)`,
		id, string(record), cause.Error(), q.now()); err != nil {
		q.log.Error("recording failed job", "uuid", id, "error", err)
	}
}

func token() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (q *Queue) reserve(ctx context.Context) (int64, string, json.RawMessage, error) {
	owner := token()
	now := q.now()
	res, err := q.db.ExecContext(ctx, `UPDATE bytepay_jobs SET reserved_by = ?, reserved_at = ?, attempts = attempts + 1 WHERE reserved_at IS NULL AND available_at <= ? ORDER BY id LIMIT 1`, owner, now, now)
	if err != nil {
		return 0, "", nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, "", nil, sql.ErrNoRows
	}
	var id int64
	var kind, payload string
	if err := q.db.QueryRowContext(ctx, `SELECT id, kind, payload FROM bytepay_jobs WHERE reserved_by = ?`, owner).Scan(&id, &kind, &payload); err != nil {
		return 0, "", nil, err
	}
	return id, kind, json.RawMessage(payload), nil
}

func (q *Queue) expire(ctx context.Context) {
	rows, err := q.db.QueryContext(ctx, `SELECT id, kind, payload FROM bytepay_jobs WHERE reserved_at IS NOT NULL AND reserved_at < ?`, q.now().Add(-staleAfter))
	if err != nil {
		q.log.Error("checking stale jobs", "error", err)
		return
	}
	type stale struct {
		id      int64
		kind    string
		payload string
	}
	var list []stale
	for rows.Next() {
		var s stale
		if rows.Scan(&s.id, &s.kind, &s.payload) == nil {
			list = append(list, s)
		}
	}
	rows.Close()
	for _, s := range list {
		res, err := q.db.ExecContext(ctx, `DELETE FROM bytepay_jobs WHERE id = ?`, s.id)
		if err != nil {
			continue
		}
		if n, _ := res.RowsAffected(); n == 1 {
			q.mu.RLock()
			display := q.handlers[s.kind].display
			q.mu.RUnlock()
			if display == "" {
				display = s.kind
			}
			q.fail(ctx, s.kind, display, json.RawMessage(s.payload), errors.New("job timed out: its worker stopped before finishing"))
		}
	}
}

func (q *Queue) Work(ctx context.Context) {
	if q.sync {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	sweep := time.NewTicker(time.Minute)
	defer sweep.Stop()
	lastError := ""
	for {
		for {
			id, kind, payload, err := q.reserve(ctx)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				if ctx.Err() == nil && err.Error() != lastError {
					q.log.Error("reserving job", "error", err)
				}
				lastError = err.Error()
				break
			}
			lastError = ""
			q.execute(ctx, kind, payload)
			if _, err := q.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM bytepay_jobs WHERE id = ?`, id); err != nil {
				q.log.Error("removing finished job", "id", id, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-q.wake:
		case <-sweep.C:
			q.expire(ctx)
		}
	}
}
