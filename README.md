# unqid

![Go](https://github.com/shivakar/unqid/actions/workflows/go.yml/badge.svg?branch=main) [![Coverage Status](https://coveralls.io/repos/github/shivakar/unqid/badge.svg?branch=main)](https://coveralls.io/github/shivakar/unqid?branch=main) [![Go Reference](https://pkg.go.dev/badge/github.com/shivakar/unqid.svg)](https://pkg.go.dev/github.com/shivakar/unqid)

**Status**: This package is in maintenance. It gets fixes but no new features. For a new project, consider UUIDv7, for example `uuid.NewV7()` in the Go standard library since Go 1.27.

Unqid is a distributed unique ID generator library for in-application embedded use.

Components of the ID:

```
| timestamp (40-bits) | machine-id (16-bits) | sequence-number (7-bits)|
```

- `timestamp` is calculated since the `epoch` of `Jan. 1, 2021`
- `machine-id` is the lower 16 bits of the machine's first private IPv4 address, or the value of `UNQID_MACHINE_ID`
- `sequence-number` is monotonically increasing number reset to 0 every millisecond

Due to the component sizes:
- The lifetime of id generation is ~34 years (2^40 - 1 milliseconds from custom epoch)
- concurrently used from ~65k hosts (2^16)
- generate 128k ids/sec per instance


## When to use (and not use)

Use this library if:
- You will generate less than 128 ids/ms (or 128k ids/sec) per instance of unqid
- You run only one instance of your app per machine or use containers with networking
- You're confident that instances of your app don't run on subnets with overlapping lower 16-bits of the network, or you set `UNQID_MACHINE_ID` for each instance
- You're ok with your application having a theoretical lifetime limit of 34 years.

## Design Goals

- No external dependencies (this might be relaxed in later versions)
- Zero configuration, i.e., import library and start generating ids (this might be relaxed in later versions)
- Roughly time sortable
- Fast id generation
- Protect against clock rollbacks
- Protect against accidental overflow of `sequence-number` component

## Installation

```
go get github.com/shivakar/unqid
```

## Usage

```
package main

import (
	"fmt"

	"github.com/shivakar/unqid"
)

func main() {
	for i := 0; i < 10; i++ {
		fmt.Println(unqid.Next())
	}
}


// Output
// 375314704840587009
// 375314704840587010
// 375314704840587011
// 375314704840587012
// 375314704840587013
// 375314704840587014
// 375314704840587015
// 375314704840587016
// 375314704840587017
// 375314704840587018
``` 


## Machine ID

By default the machine id comes from the first private IPv4 address. Hosts that share an address, such as containers on the default Docker bridge of different hosts, get the same machine id and can generate the same ids.

Set `UNQID_MACHINE_ID` to a number from 0 to 65535 to give an instance its machine id directly. The value must be different for each running instance.

```
UNQID_MACHINE_ID=42 ./myapp
```

The package panics at startup if `UNQID_MACHINE_ID` is not a valid machine id, or if it is not set and the machine has no private IPv4 address.

### Testing

```
$ go test -v -cover -covermode=atomic -bench .
=== RUN   TestInitPanics
=== RUN   TestInitPanics/machineID_error
=== RUN   TestInitPanics/max_time_exceeded
--- PASS: TestInitPanics (0.00s)
    --- PASS: TestInitPanics/machineID_error (0.00s)
    --- PASS: TestInitPanics/max_time_exceeded (0.00s)
=== RUN   Test_machineIDFromEnv
=== RUN   Test_machineIDFromEnv/valid
=== RUN   Test_machineIDFromEnv/zero
=== RUN   Test_machineIDFromEnv/max
=== RUN   Test_machineIDFromEnv/too_large
=== RUN   Test_machineIDFromEnv/negative
=== RUN   Test_machineIDFromEnv/not_a_number
--- PASS: Test_machineIDFromEnv (0.00s)
    --- PASS: Test_machineIDFromEnv/valid (0.00s)
    --- PASS: Test_machineIDFromEnv/zero (0.00s)
    --- PASS: Test_machineIDFromEnv/max (0.00s)
    --- PASS: Test_machineIDFromEnv/too_large (0.00s)
    --- PASS: Test_machineIDFromEnv/negative (0.00s)
    --- PASS: Test_machineIDFromEnv/not_a_number (0.00s)
=== RUN   Test_machineID
=== RUN   Test_machineID/valid1
=== RUN   Test_machineID/loopback
=== RUN   Test_machineID/no-private
=== RUN   Test_machineID/valid2
=== RUN   Test_machineID/invalid
--- PASS: Test_machineID (0.00s)
    --- PASS: Test_machineID/valid1 (0.00s)
    --- PASS: Test_machineID/loopback (0.00s)
    --- PASS: Test_machineID/no-private (0.00s)
    --- PASS: Test_machineID/valid2 (0.00s)
    --- PASS: Test_machineID/invalid (0.00s)
=== RUN   TestNext
=== RUN   TestNext/max_time
=== RUN   TestNext/new_millisecond
=== RUN   TestNext/same_millisecond
=== RUN   TestNext/clock_rollback
=== RUN   TestNext/sequence_full
=== RUN   TestNext/sequence_full_in_rollback
=== RUN   TestNext/last_millisecond
--- PASS: TestNext (0.00s)
    --- PASS: TestNext/max_time (0.00s)
    --- PASS: TestNext/new_millisecond (0.00s)
    --- PASS: TestNext/same_millisecond (0.00s)
    --- PASS: TestNext/clock_rollback (0.00s)
    --- PASS: TestNext/sequence_full (0.00s)
    --- PASS: TestNext/sequence_full_in_rollback (0.00s)
    --- PASS: TestNext/last_millisecond (0.00s)
=== RUN   TestNextConcurrent
--- PASS: TestNextConcurrent (0.12s)
=== RUN   ExampleNext
--- PASS: ExampleNext (0.23s)
goos: darwin
goarch: arm64
pkg: github.com/shivakar/unqid
BenchmarkUnqidID
BenchmarkUnqidID-18    	  154215	      7806 ns/op
PASS
coverage: 100.0% of statements
ok  	github.com/shivakar/unqid	1.741s
```

That's ~128k ids/sec.

## Inspirations
- https://github.com/sony/sonyflake/
- https://github.com/twitter-archive/snowflake