// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"unsafe"
)

var getTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetTcpTable")

// Query IPv4 listeners without connecting to the application or sending traffic.
func listening() map[int]bool {
	var size uint32 = 32768
	for range 3 {
		if size < 4 || size > 32<<20 {
			return nil
		}
		buf := make([]byte, size)
		rc, _, _ := getTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
		if rc == 122 {
			continue
		}
		if rc != 0 {
			return nil
		}
		ports := map[int]bool{}
		count := int(binary.LittleEndian.Uint32(buf))
		if count > (len(buf)-4)/20 {
			return nil
		}
		for i := range count {
			row := buf[4+i*20:]
			addr := binary.LittleEndian.Uint32(row[4:])
			if binary.LittleEndian.Uint32(row) == 2 && (addr == 0 || addr == 0x0100007f) {
				ports[int(binary.BigEndian.Uint16(row[8:]))] = true
			}
		}
		return ports
	}
	return nil
}
