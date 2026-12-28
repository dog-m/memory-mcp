package main

import (
	"encoding/base64"
	"encoding/binary"
	"time"
)

// using variable for testability
var getTimestamp = func() time.Time { return time.Now() }

const (
	LCG_multiplier = uint64(0x5851f42d4c957f2d)
	LCG_const      = uint64(0x14057b7ef767814f)
)

type RngState struct {
	state uint64
}

func NewLCG(seed uint64) *RngState {
	return &RngState{state: seed}
}

func (rng *RngState) Next() *RngState {
	// simple Linear Congruential Generator
	rng.state = LCG_multiplier*rng.state + LCG_const
	return rng
}

func (rng *RngState) ToString() string {
	// convert
	buff := make([]byte, 64/8)
	binary.LittleEndian.PutUint64(buff, rng.state)
	value := base64.URLEncoding.EncodeToString(buff)

	// truncate '=' padding at the end
	return value[:11]
}

func TimestampToGenerator(timestamp int64) *RngState {
	return NewLCG(uint64(timestamp)).Next()
}
