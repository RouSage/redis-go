package commands

import (
	"github.com/codecrafters-io/redis-starter-go/internal/resp"
)

func (h *Handler) xadd(args []string) (string, error) {
	if err := assertArgs(args, XADD, 5); err != nil {
		return "", err
	}

	values := args[3:]
	if len(values)%2 != 0 {
		return "", errWrongArgs(XADD)
	}

	id, err := h.store.XAdd(args[1], args[2], values...)
	if err != nil {
		return "", err
	}

	return resp.BulkString(id), nil
}

func (h *Handler) xrange(args []string) (string, error) {
	if err := assertArgs(args, XRANGE, 4); err != nil {
		return "", err
	}

	entries, err := h.store.XRange(args[1], args[2], args[3])
	if err != nil {
		return "", err
	}

	// Using RawArray to avoid double encoding of the array elements
	respEntries := make([]string, 0, len(entries))
	for _, entry := range entries {
		respEntries = append(respEntries, resp.RawArray(resp.BulkString(entry.ID), resp.Array(entry.Fields)))
	}

	return resp.RawArray(respEntries...), nil
}
