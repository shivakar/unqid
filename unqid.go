// Package unqid provides a distributed unique id generator
//
// A unqid ID is composed of
//     40 bits for time in ms since 2021-01-01
//     16 bits for a machine id generated from lower 16 bits of the first private network address
//      7 bits for a sequence number
//
// Set the environment variable UNQID_MACHINE_ID to a number from 1 to 65535 to use that as the machine id instead of the network address.
//
// unqid will panic during initialization if:
//
// - UNQID_MACHINE_ID is set but is not a valid machine id
//
// - UNQID_MACHINE_ID is not set and no private ip address could be found to generate machine id bits
//
// - If current time is past the supported max time (2055-11-04 19:53:47.775 +0000 UTC)
package unqid

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	seqBits       = 7                        // sequence bits
	machBits      = 16                       // machine id bits
	machBitsShift = seqBits                  // number of bits to shift for machine ID
	tsBits        = 40                       // timestamp bits
	tsBitsShift   = machBits + machBitsShift // timestamp bits shift
	maxSeq        = (1 << seqBits) - 1       // 2^seqBits - 1
	maxTS         = (1 << tsBits) - 1        // 2^tsBits - 1

	machineIDEnv = "UNQID_MACHINE_ID"
)

var (
	epoch, _ = time.Parse("2006-01-02 15:04:05", "2021-01-01 00:00:00")
	machID   = int64(0)

	// state holds the timestamp and sequence of the last ID in one word,
	// so that one compare-and-swap moves both.
	state atomic.Int64

	since          = time.Since
	interfaceAddrs = net.InterfaceAddrs
)

func init() {
	initialize()
}

func initialize() {
	mid, err := machineID()
	if err != nil {
		panic(err)
	}
	if mid == 0 {
		panic("invalid machine id: 0")
	}
	machID = mid << machBitsShift

	if since(epoch).Milliseconds() > maxTS {
		panic("max time exceeded")
	}
}

func machineID() (int64, error) {
	if v := os.Getenv(machineIDEnv); v != "" {
		id, err := strconv.ParseUint(v, 10, machBits)
		if err != nil {
			return 0, fmt.Errorf("invalid %s: %w", machineIDEnv, err)
		}
		return int64(id), nil
	}

	addrs, err := interfaceAddrs()
	if err != nil {
		return 0, err
	}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP
		ipBytes := ip.To4()
		if ipBytes != nil && !ip.IsLoopback() && ip.IsPrivate() {
			return int64(uint16(ipBytes[2])<<8 + uint16(ipBytes[3])), nil
		}
	}
	return 0, errors.New("no private ip address, set " + machineIDEnv)
}

// Next returns the next unique ID. It is safe for concurrent use.
//
// Calling Next will result in a panic after the supported max time (2055-11-04 19:53:47.775 +0000 UTC).
//
// If the system clock is rolled back to a time before the last generated ID (e.g. using NTP), Next keeps the last generated timestamp and continues its sequence.
//
// If the number of IDs generated in a millisecond exceeds max supported (128), Next will wait till the clock moves past that millisecond.
func Next() int64 {
	for {
		old := state.Load()
		lastTS, lastSeq := old>>seqBits, old&maxSeq

		now := since(epoch).Milliseconds()
		if now > maxTS {
			panic(fmt.Sprintf("max time exceeded: %v, maxtime: %v", now, maxTS))
		}

		var next int64
		switch {
		case now > lastTS:
			next = now << seqBits
		case lastSeq < maxSeq:
			next = old + 1
		default:
			time.Sleep(100 * time.Microsecond)
			continue
		}

		if state.CompareAndSwap(old, next) {
			return (next>>seqBits)<<tsBitsShift | machID | next&maxSeq
		}
	}
}
