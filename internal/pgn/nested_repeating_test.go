// Copyright (C) 2026 Boatkit
//
// This work is licensed under the terms of the MIT license. For a copy,
// see <https://opensource.org/licenses/MIT>.
//
// SPDX-License-Identifier: MIT

package pgn

import (
	"bytes"
	"strings"
	"testing"

	publicpgn "github.com/boatkit-io/n2k/pkg/pgn"
)

// Synthetic PGN 130822 payload using the section 11 layout. Each table
// begins with a 16-bit count followed by that many length/value pairs.
var navicoTableDump = []byte{
	0x13, 0x99, 0x11, 0xc6, 0x01, 0x0b, 0x02, 0x03, 0x00, 0x04, 0x05, 0x06, 0x07, 0x00,
	0x02, 0x00, 0x04, 0x00, 0x00, 0x80, 0x3f, 0x04, 0x00, 0x00, 0x20, 0x40, // 1.0, 2.5
	0x00, 0x00, // empty table
	0x01, 0x00, 0x04, 0x00, 0x00, 0x80, 0xbf, // -1.0
}

func TestNavicoTableDumpNestedRepeating(t *testing.T) {
	info := publicpgn.MessageInfo{PGN: 130822}
	stream := NewDataStream(navicoTableDump)
	decode, err := FindDecoder(stream, info.PGN)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decode(info, stream)
	if err != nil {
		t.Fatal(err)
	}
	dump, ok := decoded.(publicpgn.NavicoUdbDatabaseTableDump11)
	if !ok {
		t.Fatalf("decoded %T, want NavicoUdbDatabaseTableDump11", decoded)
	}
	if !stream.isEOF() || len(dump.Repeating1) != 3 {
		t.Fatalf("decoded %d tables with %d bits unread", len(dump.Repeating1), stream.remainingLength())
	}
	for i, want := range [][]float32{{1, 2.5}, {}, {-1}} {
		table := &dump.Repeating1[i]
		if table.Count == nil || int(*table.Count) != len(want) || len(table.Repeating2) != len(want) {
			t.Fatalf("table %d: got %+v, want %d values", i, table, len(want))
		}
		for j, value := range table.Repeating2 {
			if value.Length == nil || *value.Length != 4 || value.Value == nil || *value.Value != want[j] {
				t.Fatalf("table %d, row %d: got %+v, want length 4 and value %v", i, j, value, want[j])
			}
		}
		// With Count omitted, encoding derives it from the number of children.
		table.Count = nil
	}
	encoded := NewDataStream(make([]byte, MaxPGNLength))
	if _, err := EncodeStruct(&dump, encoded); err != nil {
		t.Fatal(err)
	}
	if got := encoded.GetData(); !bytes.Equal(got, navicoTableDump) {
		t.Fatalf("encoded % X, want % X", got, navicoTableDump)
	}
	if dump.Repeating1[0].Count != nil {
		t.Fatal("encoding mutated the count")
	}
	wrongCount := uint16(1)
	dump.Repeating1[0].Count = &wrongCount
	if _, err := EncodeStruct(&dump, NewDataStream(make([]byte, MaxPGNLength))); err == nil {
		t.Fatal("encoding accepted a count that disagrees with the child slice")
	}
}

func TestNavicoTableDumpRejectsInvalidNestedRepeating(t *testing.T) {
	const headerSize = 14
	tests := []struct {
		name    string
		payload []byte
		want    string
	}{
		{"missing count", append(bytes.Clone(navicoTableDump[:headerSize]), 0xff, 0xff), "missing nested repeat count"},
		{"count exceeds payload", append(bytes.Clone(navicoTableDump[:headerSize]), 0xfc, 0xff), "truncated nested repeat"},
		{"short final row", navicoTableDump[:len(navicoTableDump)-1], "truncated nested repeat"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			info := publicpgn.MessageInfo{PGN: 130822}
			stream := NewDataStream(test.payload)
			decode, err := FindDecoder(stream, info.PGN)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := decode(info, stream); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decode error = %v, want %q", err, test.want)
			}
		})
	}
}
