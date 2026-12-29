package commands

import (
	"errors"
	"fmt"
	"strings"
)

var (
	errSyntax          = errors.New("ERR syntax error")
	errInvalidExpire   = errors.New("ERR invalid expire time in 'set' command")
	errNotInteger      = errors.New("ERR value is not an integer or out of range")
	errOutOfRange      = errors.New("ERR value is out of range, must be positive")
	errInvalidTimeout  = errors.New("ERR timeout is not a float or out of range")
	errNegativeTimeout = errors.New("ERR timeout is negative")
	errUnbalancedXRead = errors.New("ERR Unbalanced 'xread' list of streams: for each stream key an ID or '$' must be specified")
)

func errWrongArgs(cmd string) error {
	return fmt.Errorf("ERR wrong number of arguments for '%s' command", strings.ToLower(cmd))
}

func errUnknownCommand(cmd string) error {
	return fmt.Errorf("ERR unknown command '%s'", cmd)
}
