// SPDX-License-Identifier: Apache-2.0
package rcfrp

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var raw string
var Version = strings.TrimSpace(raw)
