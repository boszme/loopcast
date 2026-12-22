// Package hls turns one packaged loop into an endless live HLS stream.
package hls

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// SampleRate is the clock every loop length is expressed in. Ingest makes each
// loop last a whole number of AAC frames at this rate (see docs/ARCHITECTURE.md).
const SampleRate = 48000

var errShort = errors.New("mp4: truncated box")

// eachBox calls fn for every box in b. body aliases b, so it can be edited in place.
func eachBox(b []byte, fn func(typ string, body []byte) error) error {
	for len(b) > 0 {
		if len(b) < 8 {
			return errShort
		}
		size, head := uint64(binary.BigEndian.Uint32(b)), uint64(8)
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return errShort
			}
			size, head = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size < head || size > uint64(len(b)) {
			return errShort
		}
		if err := fn(string(b[4:8]), b[head:size]); err != nil {
			return err
		}
		b = b[size:]
	}
	return nil
}

// Timescales reads the timescale of each track ID from an init segment.
func Timescales(init []byte) (map[uint32]uint32, error) {
	out := map[uint32]uint32{}
	var id uint32
	var walk func(string, []byte) error
	walk = func(typ string, b []byte) error {
		switch typ {
		case "moov", "mdia":
			return eachBox(b, walk)
		case "trak":
			id = 0
			return eachBox(b, walk)
		case "tkhd", "mdhd":
			// version(1) flags(3) creation+modification (2x4 or 2x8), then the field we want.
			off := 12
			if len(b) > 0 && b[0] == 1 {
				off = 20
			}
			if len(b) < off+4 {
				return errShort
			}
			v := binary.BigEndian.Uint32(b[off:])
			if typ == "tkhd" {
				id = v
			} else {
				out[id] = v
			}
		}
		return nil
	}
	if err := eachBox(init, walk); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("mp4: no tracks in init segment")
	}
	return out, nil
}

// Retime shifts a media segment in place by pass whole loops of loopTicks
// (at SampleRate), and sets its fragment sequence numbers from seq.
//
// The shift is computed from zero each time, so rounding never accumulates.
func Retime(seg []byte, scales map[uint32]uint32, pass, loopTicks uint64, seq uint32) error {
	var id uint32
	var walk func(string, []byte) error
	walk = func(typ string, b []byte) error {
		switch typ {
		case "moof":
			return eachBox(b, walk)
		case "traf":
			id = 0
			return eachBox(b, walk)
		case "mfhd":
			if len(b) < 8 {
				return errShort
			}
			binary.BigEndian.PutUint32(b[4:], seq)
			seq++
		case "tfhd":
			if len(b) < 8 {
				return errShort
			}
			id = binary.BigEndian.Uint32(b[4:])
		case "tfdt":
			if len(b) < 12 || b[0] != 1 {
				return errors.New("mp4: need a 64-bit tfdt")
			}
			ts, ok := scales[id]
			if !ok {
				return fmt.Errorf("mp4: unknown track %d", id)
			}
			v := binary.BigEndian.Uint64(b[4:])
			binary.BigEndian.PutUint64(b[4:], v+shift(pass, loopTicks, uint64(ts)))
		case "sidx":
			// version+flags, reference ID, timescale, 64-bit earliest presentation time
			if len(b) < 20 || b[0] != 1 {
				return errors.New("mp4: need a 64-bit sidx")
			}
			ts := uint64(binary.BigEndian.Uint32(b[8:]))
			v := binary.BigEndian.Uint64(b[12:])
			binary.BigEndian.PutUint64(b[12:], v+shift(pass, loopTicks, ts))
		}
		return nil
	}
	return eachBox(seg, walk)
}

func shift(pass, loopTicks, timescale uint64) uint64 {
	return (pass*loopTicks*timescale + SampleRate/2) / SampleRate
}
