// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"encoding/binary"
	"net/netip"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var ipHelper = windows.NewLazySystemDLL("iphlpapi.dll")
var tcpOwners = ipHelper.NewProc("GetExtendedTcpTable")
var udpOwners = ipHelper.NewProc("GetExtendedUdpTable")

func processName(pid uint32) string {
	if pid == 4 {
		return "System"
	}
	h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buf[:size]))
}

// Read local owner tables only. Wildcard IPv6 sockets can be reached on ::1
// even when a process has disabled dual-stack mode.
func localPorts(protocol string, names, ipv6 bool) map[int]string {
	family := uintptr(windows.AF_INET)
	fn, class, rowSize, offset := tcpOwners, uintptr(3), 24, 4
	if protocol == "udp" {
		fn, class, rowSize, offset = udpOwners, 1, 12, 0
	}
	if ipv6 {
		family, rowSize, offset = windows.AF_INET6, 56, 16
		if protocol == "udp" {
			rowSize = 28
		}
	}
	size := uint32(32768)
	for range 3 {
		if size < 4 || size > 32<<20 {
			return nil
		}
		buf := make([]byte, size)
		rc, _, _ := fn.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, family, class, 0)
		if rc == 122 {
			continue
		}
		if rc != 0 {
			return nil
		}
		ports := map[int]string{}
		owners := map[uint32]string{}
		count := int(binary.LittleEndian.Uint32(buf))
		if count > (len(buf)-4)/rowSize {
			return nil
		}
		for i := range count {
			row := buf[4+i*rowSize:]
			if ipv6 {
				addr := netip.AddrFrom16([16]byte(row[:16]))
				if !addr.IsUnspecified() && addr != netip.IPv6Loopback() {
					continue
				}
			} else if addr := binary.LittleEndian.Uint32(row[offset:]); addr != 0 && addr != 0x0100007f {
				continue
			}
			port := int(binary.BigEndian.Uint16(row[offset+4:]))
			name := ""
			if names {
				pid := binary.LittleEndian.Uint32(row[rowSize-4:])
				if _, ok := owners[pid]; !ok {
					owners[pid] = processName(pid)
				}
				name = owners[pid]
			}
			ports[port] = name
		}
		return ports
	}
	return nil
}
