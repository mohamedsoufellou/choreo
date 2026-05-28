package mcp

import "errors"

var errNotAttached = errors.New("no device attached — call attach_device first")
