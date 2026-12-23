package db

import (
	"errors"
	"slices"
	"sync"
	"time"
)

var ErrWrongType = errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")

type value interface {
	Type() string
}

type stringValue string
type listValue []string

func (stringValue) Type() string { return "string" }
func (listValue) Type() string   { return "list" }

type waiter struct {
	ch chan string // buffered, cap 1
}

type data struct {
	value     value
	expiresAt time.Time
}

func (d data) expired(now time.Time) bool {
	return !d.expiresAt.IsZero() && now.After(d.expiresAt)
}

type DB struct {
	store   map[string]data
	waiters map[string][]*waiter
	mu      sync.Mutex
}

func New() *DB {
	return &DB{
		store:   make(map[string]data),
		waiters: make(map[string][]*waiter),
	}
}

func (db *DB) Set(key, value string, ttl time.Duration) {
	db.mu.Lock()
	defer db.mu.Unlock()

	d := data{value: stringValue(value)}
	if ttl > 0 {
		d.expiresAt = time.Now().Add(ttl)
	}
	db.store[key] = d
}

func (db *DB) Get(key string) (string, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	d, ok := db.lookup(key)
	if !ok {
		return "", ok, nil
	}

	s, ok := d.value.(stringValue)
	if !ok {
		return "", ok, ErrWrongType
	}

	return string(s), ok, nil
}

func (db *DB) Type(key string) string {
	db.mu.Lock()
	defer db.mu.Unlock()

	data, ok := db.lookup(key)
	if !ok {
		return "none"
	}

	return data.value.Type()
}

func (db *DB) RPush(key string, values ...string) (int, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	// TODO: keep TTL when EXPIRE exists
	list, err := db.lookupList(key)
	if err != nil {
		return 0, err
	}

	list = append(list, values...)
	length := len(list)
	list = db.serveWaiters(key, list)
	db.settleList(key, list)

	return length, nil
}

func (db *DB) LPush(key string, values ...string) (int, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	// TODO: keep TTL when EXPIRE exists
	list, err := db.lookupList(key)
	if err != nil {
		return 0, err
	}

	slices.Reverse(values)
	list = append(values, list...)
	length := len(list)
	list = db.serveWaiters(key, list)
	db.settleList(key, list)

	return length, nil
}

func (db *DB) LPop(key string, num int) ([]string, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	return db.lpop(key, num)
}

func (db *DB) BLPop(key string, timeout time.Duration) ([]string, bool, error) {
	db.mu.Lock()

	values, ok, err := db.lpop(key, 1)
	if err != nil {
		db.mu.Unlock()
		return nil, false, err
	}
	if ok {
		db.mu.Unlock()
		values = append([]string{key}, values...)
		return values, ok, nil
	}

	w := &waiter{ch: make(chan string, 1)}
	db.waiters[key] = append(db.waiters[key], w)
	db.mu.Unlock()

	var expired <-chan time.Time
	if timeout > 0 {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		expired = timer.C
	}

	select {
	case value := <-w.ch:
		return []string{key, value}, true, nil
	case <-expired:
		db.mu.Lock()
		defer db.mu.Unlock()

		db.removeWaiter(key, w)

		select {
		case value := <-w.ch:
			return []string{key, value}, true, nil
		default:
			return nil, false, nil
		}
	}
}

func (db *DB) LRange(key string, start, stop int) ([]string, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	list, err := db.lookupList(key)
	if err != nil {
		return nil, err
	}

	if start < 0 {
		start = max(0, len(list)+start)
	}
	if stop < 0 {
		stop = len(list) + stop
	}

	if start > stop || start >= len(list) {
		return []string{}, nil
	}
	if stop >= len(list) {
		stop = len(list) - 1
	}

	return slices.Clone(list[start : stop+1]), nil
}

func (db *DB) LLen(key string) (int, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	list, err := db.lookupList(key)
	if err != nil {
		return 0, err
	}

	return len(list), nil
}

func (db *DB) serveWaiters(key string, list listValue) listValue {
	waiters := db.waiters[key]

	// FIFO serve waiters with available list values
	for len(waiters) > 0 && len(list) > 0 {
		waiters[0].ch <- list[0]
		waiters, list = waiters[1:], list[1:]
	}

	if len(waiters) == 0 {
		delete(db.waiters, key)
	} else {
		db.waiters[key] = waiters
	}

	return list
}

func (db *DB) removeWaiter(key string, w *waiter) {
	waiters := slices.DeleteFunc(db.waiters[key], func(x *waiter) bool {
		return x == w
	})
	if len(waiters) == 0 {
		delete(db.waiters, key)
	} else {
		db.waiters[key] = waiters
	}
}

func (db *DB) lpop(key string, num int) (listValue, bool, error) {
	list, err := db.lookupList(key)
	if err != nil {
		return nil, false, err
	}
	if len(list) == 0 {
		return nil, false, nil
	}

	num = min(num, len(list))
	values := list[:num]

	db.settleList(key, slices.Clone(list[num:]))

	return values, true, nil
}

func (db *DB) lookup(key string) (data, bool) {
	d, ok := db.store[key]
	if !ok {
		return data{}, ok
	}

	// lazy expiry on read
	if d.expired(time.Now()) {
		db.delete(key)
		return data{}, false
	}

	return d, ok
}

func (db *DB) lookupList(key string) (listValue, error) {
	d, ok := db.lookup(key)
	if !ok {
		return nil, nil
	}

	list, ok := d.value.(listValue)
	if !ok {
		return nil, ErrWrongType
	}

	return list, nil
}

func (db *DB) settleList(key string, list listValue) {
	if len(list) == 0 {
		db.delete(key)
		return
	}

	db.store[key] = data{value: list}
}

func (db *DB) delete(key string) {
	delete(db.store, key)
}
