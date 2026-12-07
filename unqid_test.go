package unqid

import (
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

func TestInitPanics(t *testing.T) {
	origEpoch, origMachID := epoch, machID
	defer func() {
		interfaceAddrs = net.InterfaceAddrs
		epoch = origEpoch
		machID = origMachID
	}()
	t.Setenv(machineIDEnv, "")

	t.Run("machineID error", func(t *testing.T) {
		defer func() { _ = recover() }()
		interfaceAddrs = func() ([]net.Addr, error) {
			return nil, errors.New("machine id error")
		}
		initialize()
		t.Errorf("should have panicked")
	})

	t.Run("machineID zero", func(t *testing.T) {
		defer func() { _ = recover() }()
		interfaceAddrs = func() ([]net.Addr, error) {
			_, ipn, err := net.ParseCIDR("192.168.0.0/24")
			return []net.Addr{ipn}, err
		}
		initialize()
		t.Errorf("should have panicked")
	})

	t.Run("machineID zero from env", func(t *testing.T) {
		defer func() { _ = recover() }()
		t.Setenv(machineIDEnv, "0")
		initialize()
		t.Errorf("should have panicked")
	})

	t.Run("max time exceeded", func(t *testing.T) {
		defer func() { _ = recover() }()
		t.Setenv(machineIDEnv, "1")
		epoch = time.Now().Add(time.Duration(-1*(1<<tsBits)) * time.Millisecond)
		initialize()
		t.Errorf("should have panicked")
	})

}

func Test_machineIDFromEnv(t *testing.T) {
	defer func() {
		interfaceAddrs = net.InterfaceAddrs
	}()
	interfaceAddrs = func() ([]net.Addr, error) {
		return nil, errors.New("must not read the network")
	}

	tests := []struct {
		name    string
		value   string
		want    int64
		wantErr bool
	}{
		{"valid", "513", 513, false},
		{"max", "65535", 65535, false},
		{"too large", "65536", 0, true},
		{"negative", "-1", 0, true},
		{"not a number", "host-a", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(machineIDEnv, tt.value)
			got, err := machineID()
			if (err != nil) != tt.wantErr {
				t.Errorf("machineID() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("machineID() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_machineID(t *testing.T) {
	defer func() {
		interfaceAddrs = net.InterfaceAddrs
	}()
	t.Setenv(machineIDEnv, "")

	tests := []struct {
		name    string
		ipnet   string
		want    int64
		wantErr bool
	}{
		{"valid1", "192.168.1.210/32", (1<<8 + 210), false},
		{"loopback", "127.0.0.1/8", 0, true},
		{"no-private", "77.73.33.222/32", 0, true},
		{"valid2", "10.10.10.201/24", (10 << 8), false},
		{"invalid", "22/22", 0, true},
	}
	lb := &net.IPAddr{IP: []byte{127, 0, 0, 1}, Zone: ""}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ipnet, err := net.ParseCIDR(tt.ipnet)
			interfaceAddrs = func() ([]net.Addr, error) {
				if err != nil {
					return nil, err
				}
				ips := []net.Addr{lb, ipnet}
				return ips, err
			}
			got, err := machineID()
			if (err != nil) != tt.wantErr {
				t.Errorf("machineID() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("machineID() = %v, want %v", got, tt.want)
			}
		})
	}
}

// fakeClock returns the given elapsed milliseconds in sequence and then
// repeats the last one.
func fakeClock(ms ...int64) func(time.Time) time.Duration {
	i := 0
	return func(time.Time) time.Duration {
		d := time.Duration(ms[i]) * time.Millisecond
		if i < len(ms)-1 {
			i++
		}
		return d
	}
}

func TestNext(t *testing.T) {
	origMachID := machID
	machID = 336 << machBitsShift
	t.Cleanup(func() {
		machID = origMachID
		since = time.Since
		state.Store(0)
	})

	id := func(ts, seq int64) int64 { return ts<<tsBitsShift | machID | seq }
	tests := []struct {
		name        string
		lastTS      int64
		lastSeq     int64
		clock       []int64
		want        int64
		expectPanic bool
	}{
		{"max time", 0, 0, []int64{maxTS + 1}, 0, true},
		{"new millisecond", 100, 5, []int64{101}, id(101, 0), false},
		{"same millisecond", 100, 5, []int64{100}, id(100, 6), false},
		{"clock rollback", 100, 5, []int64{90}, id(100, 6), false},
		{"sequence full", 100, maxSeq, []int64{100, 100, 101}, id(101, 0), false},
		{"sequence full in rollback", 100, maxSeq, []int64{90, 101}, id(101, 0), false},
		{"last millisecond", maxTS - 1, 0, []int64{maxTS}, id(maxTS, 0), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			since = fakeClock(tt.clock...)
			state.Store(tt.lastTS<<seqBits | tt.lastSeq)
			if tt.expectPanic {
				defer func() {
					if recover() == nil {
						t.Errorf("Next() should have panicked")
					}
				}()
			}
			got := Next()
			if got != tt.want {
				t.Errorf("Next() = %v, want %v", got, tt.want)
			}
			if got < 0 {
				t.Errorf("Next() = %v, want a positive id", got)
			}
		})
	}
}

func TestNextConcurrent(t *testing.T) {
	const workers, perWorker = 8, 2000

	ids := make([][]int64, workers)
	var wg sync.WaitGroup
	for w := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids[w] = make([]int64, perWorker)
			for i := range ids[w] {
				ids[w][i] = Next()
			}
		}()
	}
	wg.Wait()

	seen := make(map[int64]struct{}, workers*perWorker)
	for _, batch := range ids {
		for i, id := range batch {
			if _, dup := seen[id]; dup {
				t.Fatalf("duplicate id: %v", id)
			}
			seen[id] = struct{}{}
			if i > 0 && id <= batch[i-1] {
				t.Fatalf("ids not increasing: %v then %v", batch[i-1], id)
			}
		}
	}
}
