package commands

import (
	"math"
	"strconv"
	"time"

	"github.com/codecrafters-io/redis-starter-go/internal/resp"
)

func (h *Handler) rpush(args []string) (string, error) {
	if err := assertArgs(args, RPUSH, 3); err != nil {
		return "", err
	}

	length, err := h.store.RPush(args[1], args[2:]...)
	if err != nil {
		return "", err
	}

	return resp.Int(length), nil
}

func (h *Handler) lpush(args []string) (string, error) {
	if err := assertArgs(args, LPUSH, 3); err != nil {
		return "", err
	}

	length, err := h.store.LPush(args[1], args[2:]...)
	if err != nil {
		return "", err
	}

	return resp.Int(length), nil
}

func (h *Handler) lpop(args []string) (string, error) {
	if err := assertArgs(args, LPOP, 2); err != nil {
		return "", err
	}

	num := 1
	hasCount := len(args) > 2
	if hasCount {
		count, err := strconv.Atoi(args[2])
		if err != nil {
			return "", errNotInteger
		}
		if count < 0 {
			return "", errOutOfRange
		}

		num = count
	}

	values, ok, err := h.store.LPop(args[1], num)
	if err != nil {
		return "", err
	}
	if !ok {
		return resp.NullBulkString(), nil
	}

	if hasCount {
		return resp.Array(values), nil
	}
	return resp.BulkString(values[0]), nil
}

func (h *Handler) blpop(args []string) (string, error) {
	if err := assertArgs(args, BLPOP, 3); err != nil {
		return "", err
	}

	timeout, err := strconv.ParseFloat(args[2], 64)
	if err != nil || math.IsNaN(timeout) || math.IsInf(timeout, 0) {
		return "", errInvalidTimeout
	}
	if timeout < 0 {
		return "", errNegativeTimeout
	}

	values, ok, err := h.store.BLPop(args[1], time.Duration(timeout*float64(time.Second)))
	if err != nil {
		return "", err
	}
	if !ok {
		return resp.NullArray(), nil
	}

	return resp.Array(values), nil
}

func (h *Handler) lrange(args []string) (string, error) {
	if err := assertExactArgs(args, LRANGE, 4); err != nil {
		return "", err
	}

	start, err := strconv.Atoi(args[2])
	if err != nil {
		return "", errNotInteger
	}

	stop, err := strconv.Atoi(args[3])
	if err != nil {
		return "", errNotInteger
	}

	values, err := h.store.LRange(args[1], start, stop)
	if err != nil {
		return "", err
	}

	return resp.Array(values), nil
}

func (h *Handler) llen(args []string) (string, error) {
	if err := assertExactArgs(args, LLEN, 2); err != nil {
		return "", err
	}

	length, err := h.store.LLen(args[1])
	if err != nil {
		return "", err
	}

	return resp.Int(length), nil
}

func (h *Handler) typeCMD(args []string) (string, error) {
	if err := assertExactArgs(args, TYPE, 2); err != nil {
		return "", err
	}

	value := h.store.Type(args[1])

	return resp.SimpleString(value), nil
}
