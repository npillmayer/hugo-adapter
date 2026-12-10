package fontset

import (
	"encoding/binary"
	"fmt"
	"sort"
)

// staticFont is a bounded format/structure gate matching tyse-pre-v1. It is not
// a full shaping or glyph-coverage test; preparation/rendering still check actual content.
func staticFont(b []byte) error {
	if len(b) < 12 || len(b) > 32<<20 || binary.BigEndian.Uint32(b[:4]) != 0x00010000 {
		return fmt.Errorf("expected a static single-face TrueType font")
	}
	n := int(binary.BigEndian.Uint16(b[4:6]))
	if n == 0 || n > 256 || len(b) < 12+16*n {
		return fmt.Errorf("invalid SFNT directory")
	}
	tables := map[string][]byte{}
	type span struct{ start, end int }
	spans := []span{}
	for i := 0; i < n; i++ {
		e := b[12+i*16:]
		tag := string(e[:4])
		off, size := uint64(binary.BigEndian.Uint32(e[8:12])), uint64(binary.BigEndian.Uint32(e[12:16]))
		if _, ok := tables[tag]; ok || off < uint64(12+16*n) || off+size > uint64(len(b)) {
			return fmt.Errorf("invalid/duplicate font table %s", tag)
		}
		switch tag {
		case "CFF ", "CFF2", "fvar", "gvar", "avar", "HVAR", "VVAR", "MVAR", "COLR", "CPAL", "SVG ", "CBDT", "CBLC", "sbix", "EBDT", "EBLC":
			return fmt.Errorf("font table %s outside tyse-pre-v1", tag)
		}
		tables[tag] = b[int(off):int(off+size)]
		if size > 0 {
			spans = append(spans, span{int(off), int(off + size)})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return fmt.Errorf("overlapping font tables")
		}
	}
	for tag, min := range map[string]int{"head": 54, "hhea": 36, "hmtx": 4, "maxp": 32, "cmap": 4, "name": 6, "OS/2": 68, "post": 32, "glyf": 1, "loca": 4, "GSUB": 10, "GPOS": 10} {
		if len(tables[tag]) < min {
			return fmt.Errorf("missing/truncated required font table %s", tag)
		}
	}
	head, maxp, hhea := tables["head"], tables["maxp"], tables["hhea"]
	if binary.BigEndian.Uint32(head[12:16]) != 0x5f0f3cf5 {
		return fmt.Errorf("invalid head magic")
	}
	units := binary.BigEndian.Uint16(head[18:20])
	ng := int(binary.BigEndian.Uint16(maxp[4:6]))
	nh := int(binary.BigEndian.Uint16(hhea[34:36]))
	if units < 16 || units > 16384 || ng == 0 || nh < 1 || nh > ng || len(tables["hmtx"]) < nh*4+(ng-nh)*2 {
		return fmt.Errorf("invalid font metrics")
	}
	format := binary.BigEndian.Uint16(head[50:52])
	width := 2
	if format == 1 {
		width = 4
	} else if format != 0 {
		return fmt.Errorf("invalid loca format")
	}
	loca := tables["loca"]
	if len(loca) < (ng+1)*width {
		return fmt.Errorf("truncated loca")
	}
	var prev uint32
	for i := 0; i <= ng; i++ {
		var off uint32
		if width == 2 {
			off = uint32(binary.BigEndian.Uint16(loca[i*2:])) * 2
		} else {
			off = binary.BigEndian.Uint32(loca[i*4:])
		}
		if off < prev || uint64(off) > uint64(len(tables["glyf"])) {
			return fmt.Errorf("invalid glyph extent")
		}
		prev = off
	}
	return nil
}
