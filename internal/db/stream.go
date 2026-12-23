package db

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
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
	if parsedID == (streamID{}) {
		return "", ErrStreamIDZero
	}
	stream, err := db.lookupStream(key)
	if err != nil {
		return "", err
	}

	if len(stream) > 0 {
		topID := stream[len(stream)-1].id
		if err := validateStreamID(parsedID, topID); err != nil {
			return "", err
		}
	}

	entry := streamEntry{
		id:     parsedID,
		fields: values,
	}
	stream = append(stream, entry)
	db.store[key] = data{value: stream}

	return entry.id.String(), nil
}

func validateStreamID(id streamID, topID streamID) error {
	if id.ms < topID.ms || (id.ms == topID.ms && id.seq <= topID.seq) {
		return ErrSmallStreamID
	}

	return nil
}

func parseStreamID(id string) (streamID, error) {
	msStr, seqStr, ok := strings.Cut(id, "-")
	if !ok {
		return streamID{}, ErrInvalidStreamID
	}
	ms, err := strconv.ParseUint(msStr, 10, 64)
	if err != nil {
		return streamID{}, ErrInvalidStreamID
	}
	seq, err := strconv.ParseUint(seqStr, 10, 64)
	if err != nil {
		return streamID{}, ErrInvalidStreamID
	}

	return streamID{ms: ms, seq: seq}, nil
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
