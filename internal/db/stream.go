package db

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidStreamID = errors.New("ERR Invalid stream ID specified as stream command argument")
	ErrStreamIDZero    = errors.New("ERR The ID specified in XADD must be greater than 0-0")
	ErrSmallStreamID   = errors.New("ERR The ID specified in XADD is equal or smaller than the target stream top item")
)

type streamID struct {
	ms  uint64
	seq uint64
}

func (id streamID) String() string {
	return fmt.Sprintf("%d-%d", id.ms, id.seq)
}

func (id streamID) compare(other streamID) int {
	if id.ms < other.ms || (id.ms == other.ms && id.seq < other.seq) {
		return -1
	}
	if id.ms > other.ms || (id.ms == other.ms && id.seq > other.seq) {
		return 1
	}

	return 0
}

type streamEntry struct {
	id     streamID
	fields []string
}

type streamValue []streamEntry

func (streamValue) Type() string { return "stream" }

func (db *DB) XAdd(key string, id string, values ...string) (string, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	parsedID, err := parseStreamID(id)
	if err != nil {
		return "", err
	}
	if !parsedID.autoSeq && parsedID.id == (streamID{}) {
		return "", ErrStreamIDZero
	}
	stream, err := db.lookupStream(key)
	if err != nil {
		return "", err
	}
	topItem, hasTopItem := getTopStreamItem(stream)

	if parsedID.autoFull {
		now := uint64(time.Now().UnixMilli())
		parsedID.id.ms = now
		if hasTopItem {
			parsedID.id.ms = max(now, topItem.id.ms)
		}
	}
	// - if the stream is empty for a given ms, the seq starts at 0
	// - if there are already entries with the same ms, the new seq is the last seq plus 1
	// - the only exception is when the ms is 0, in that case, the default seq starts at 1
	if parsedID.autoSeq {
		switch {
		case hasTopItem && topItem.id.ms == parsedID.id.ms:
			parsedID.id.seq = topItem.id.seq + 1
		case parsedID.id.ms == 0:
			parsedID.id.seq = 1
		}
	}

	if hasTopItem {
		if err := validateStreamID(parsedID.id, topItem.id); err != nil {
			return "", err
		}
	}

	entry := streamEntry{
		id:     parsedID.id,
		fields: values,
	}
	stream = append(stream, entry)
	db.store[key] = data{value: stream}

	return entry.id.String(), nil
}

type StreamEntryResponse struct {
	ID     string
	Fields []string
}

func (db *DB) XRange(key, start, end string) ([]StreamEntryResponse, error) {
	parsedStart, err := parseRangeID(start, 0)
	if err != nil {
		return nil, err
	}
	parsedEnd, err := parseRangeID(end, math.MaxUint64)
	if err != nil {
		return nil, err
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	stream, err := db.lookupStream(key)
	if err != nil {
		return nil, err
	}

	resp := []StreamEntryResponse{}
	for _, entry := range stream {
		if entry.id.compare(parsedStart) < 0 || entry.id.compare(parsedEnd) > 0 {
			continue
		}

		resp = append(resp, StreamEntryResponse{ID: entry.id.String(), Fields: entry.fields})
	}

	return resp, nil
}

type StreamResponse struct {
	Key     string
	Entries []StreamEntryResponse
}

func (db *DB) XRead(keys, ids []string) ([]StreamResponse, error) {
	parsedIDs := make([]streamID, 0, len(ids))
	for _, id := range ids {
		parsedID, err := parseRangeID(id, 0)
		if err != nil {
			return nil, err
		}
		parsedIDs = append(parsedIDs, parsedID)
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	resp := make([]StreamResponse, 0, len(keys))

	for i := range len(keys) {
		key, id := keys[i], parsedIDs[i]

		stream, err := db.lookupStream(key)
		if err != nil {
			return nil, err
		}

		entries := []StreamEntryResponse{}
		for _, entry := range stream {
			if entry.id.compare(id) <= 0 {
				continue
			}

			entries = append(entries, StreamEntryResponse{ID: entry.id.String(), Fields: entry.fields})
		}

		// skip empty streams
		if len(entries) > 0 {
			resp = append(resp, StreamResponse{Key: key, Entries: entries})
		}
	}

	return resp, nil
}

func (db *DB) lookupStream(key string) (streamValue, error) {
	d, ok := db.lookup(key)
	if !ok {
		return nil, nil
	}

	stream, ok := d.value.(streamValue)
	if !ok {
		return nil, ErrWrongType
	}

	return stream, nil
}

func getTopStreamItem(stream streamValue) (streamEntry, bool) {
	if len(stream) == 0 {
		return streamEntry{}, false
	}

	return stream[len(stream)-1], true
}

func validateStreamID(id streamID, topID streamID) error {
	if id.ms < topID.ms || (id.ms == topID.ms && id.seq <= topID.seq) {
		return ErrSmallStreamID
	}

	return nil
}

func parseRangeID(id string, defaultSeq uint64) (streamID, error) {
	switch id {
	case "-":
		return streamID{ms: 0, seq: 0}, nil
	case "+":
		return streamID{ms: math.MaxUint64, seq: math.MaxUint64}, nil
	}

	msStr, seqStr, hasSeq := strings.Cut(id, "-")

	ms, err := strconv.ParseUint(msStr, 10, 64)
	if err != nil {
		return streamID{}, ErrInvalidStreamID
	}
	if !hasSeq {
		return streamID{ms: ms, seq: defaultSeq}, nil
	}

	seq, err := strconv.ParseUint(seqStr, 10, 64)
	if err != nil {
		return streamID{}, ErrInvalidStreamID
	}

	return streamID{ms: ms, seq: seq}, nil
}

type streamIDArg struct {
	id       streamID
	autoSeq  bool
	autoFull bool
}

func parseStreamID(id string) (streamIDArg, error) {
	result := streamIDArg{}

	if id == "*" {
		result.autoSeq = true
		result.autoFull = true
		return result, nil
	}

	msStr, seqStr, ok := strings.Cut(id, "-")
	if !ok {
		return result, ErrInvalidStreamID
	}
	ms, err := strconv.ParseUint(msStr, 10, 64)
	if err != nil {
		return result, ErrInvalidStreamID
	}
	result.id.ms = ms

	if seqStr == "*" {
		result.autoSeq = true
		return result, nil
	}

	seq, err := strconv.ParseUint(seqStr, 10, 64)
	if err != nil {
		return result, ErrInvalidStreamID
	}
	result.id.seq = seq

	return result, nil
}
