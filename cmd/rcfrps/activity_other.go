// SPDX-License-Identifier: Apache-2.0
//go:build !linux

package main

func observe(_ int) (func(), error) { return func() {}, nil }
