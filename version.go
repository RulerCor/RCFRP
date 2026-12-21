// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package rcfrp

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var raw string
var Version = strings.TrimSpace(raw)
