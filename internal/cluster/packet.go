// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

const maxPacket = 65507

func WritePacket(c net.Conn, b []byte) error {
	if len(b) > maxPacket {
		return errors.New("datagram too large")
	}
	var size [2]byte
	binary.BigEndian.PutUint16(size[:], uint16(len(b)))
	c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, e := c.Write(size[:]); e != nil {
		return e
	}
	if len(b) == 0 {
		return nil
	}
	_, e := c.Write(b)
	return e
}
func ReadPacket(c net.Conn, b []byte) (int, error) {
	var size [2]byte
	// The association owner controls the read deadline. Resetting it here
	// could cancel a concurrent shutdown and stall the worker for a minute.
	if _, e := io.ReadFull(c, size[:]); e != nil {
		return 0, e
	}
	n := int(binary.BigEndian.Uint16(size[:]))
	if n > maxPacket || n > len(b) {
		return 0, errors.New("invalid datagram")
	}
	return io.ReadFull(c, b[:n])
}

// One stream per observed sender. An agent supplies payloads only and cannot
// choose or spoof a destination. Each mapping ends after a minute of silence.
type association struct {
	packets chan []byte
}

func (p *line) datagrams() {
	var mu sync.Mutex
	peers := map[netip.AddrPort]*association{}
	start := func(peer netip.AddrPort, a *association) {
		defer p.wg.Done()
		defer p.working()()
		defer func() {
			mu.Lock()
			delete(peers, peer)
			mu.Unlock()
		}()
		stream, e := p.open(peer)
		if e != nil {
			return
		}
		defer stream.Close()
		done := make(chan struct{})
		stop := make(chan struct{})
		defer func() {
			close(stop)
			stream.SetDeadline(time.Now())
			<-done
		}()
		go func() {
			defer close(done)
			buf := make([]byte, maxPacket)
			for {
				n, e := ReadPacket(stream, buf)
				if e != nil || !p.charge(n) {
					return
				}
				select {
				case <-stop:
					return
				default:
				}
				if _, e = p.uc.WriteToUDPAddrPort(buf[:n], peer); e != nil {
					return
				}
			}
		}()
		for {
			select {
			case <-p.ctx.Done():
				return
			case <-done:
				return
			case b := <-a.packets:
				if !p.charge(len(b)) || WritePacket(stream, b) != nil {
					return
				}
				stream.SetReadDeadline(time.Now().Add(time.Minute))
			case <-time.After(time.Minute):
				return
			}
		}
	}
	buf := make([]byte, maxPacket)
	for {
		n, peer, e := p.uc.ReadFromUDPAddrPort(buf)
		if e != nil {
			return
		}
		mu.Lock()
		a := peers[peer]
		if a == nil && len(peers) < 256 {
			a = &association{packets: make(chan []byte, 8)}
			peers[peer] = a
			p.wg.Add(1)
			go start(peer, a)
		}
		mu.Unlock()
		if a != nil && len(a.packets) < cap(a.packets) {
			select {
			case a.packets <- append([]byte(nil), buf[:n]...):
			default:
			}
		}
	}
}
