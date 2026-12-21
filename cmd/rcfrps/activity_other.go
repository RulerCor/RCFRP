// SPDX-License-Identifier: LicenseRef-MITNC-1.0
//go:build !linux

package main

import "github.com/RulerCor/RCFRP/internal/cluster"

func observeOrg(_ int, _ *cluster.Server) (func(), error) { return func() {}, nil }

func observe(_ int) (func(), error) { return func() {}, nil }
