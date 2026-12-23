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
