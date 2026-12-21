// SPDX-License-Identifier: LicenseRef-MITNC-1.0
//go:build !windows

package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

func localPorts(protocol string, _ bool, ipv6 bool) map[int]string {
	name, anyAddr, localAddr := protocol, "00000000", "0100007F"
	if ipv6 {
		name += "6"
		anyAddr, localAddr = "00000000000000000000000000000000", "00000000000000000000000001000000"
	}
	file, e := os.Open("/proc/net/" + name)
	if e != nil {
		return nil
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	out := map[int]string{}
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 || protocol == "tcp" && fields[3] != "0A" || protocol == "udp" && fields[3] != "07" {
			continue
		}
		addr, hex, ok := strings.Cut(fields[1], ":")
		if !ok || addr != anyAddr && addr != localAddr {
			continue
		}
		if port, e := strconv.ParseUint(hex, 16, 16); e == nil {
			out[int(port)] = ""
		}
	}
	if sc.Err() != nil {
		return nil
	}
	return out
}
