// SPDX-License-Identifier: LicenseRef-MITNC-1.0
//go:build !windows

package main

import "context"

func (r *router) desktop(_ context.CancelFunc) func() { return func() {} }
