package issues

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"maps"
	"os"
	"slices"
	"sort"

	"github.com/guilbep/git-board/kernel"
	bsync "github.com/guilbep/git-board/sync"
)

// The kept records' file: one header, an index sorted by issue id, then
// two sections. links holds each issue's records without Seen/Posted, one
// after the other (a list reads it whole, in one read); full holds one
// block per issue with everything (a thread reads its issue's alone).
//
//	0  "GBRI"
//	4  u32 version (keptVersion)
//	8  u32 crc of [12, linksBase): the header after it, the index, the ids
//	12 u32 crc of the links section
//	16 u32 n, the issues
//	20 u32 indexBase, idsBase, linksBase, fullBase, end (the file's size)
//	40 str sum, str repo (withRepo's walk over every record)
//	indexBase: n entries of 6 u32: idOff idLen (in ids), fullOff fullLen
//	           (in full), fullCRC, pad
//
// A str is a u32 length and its bytes. Any read past a bound, a crc that
// doesn't match, or a block that doesn't decode is errBadKept.
// spike: the link fields are stored twice (links and full) and the ids
// three times: 11.2 MB for 7.0 MB of JSON on 20k issues. A landing keeps
// Seen/Posted alone in full, and drops the per-record Issue.
var errBadKept = errors.New("the kept records don't read")

const (
	keptMagic  = "GBRI"
	headerSize = 40
	entrySize  = 24
)

type wbuf []byte

func (b *wbuf) u32(v uint32) { *b = binary.LittleEndian.AppendUint32(*b, v) }
func (b *wbuf) str(s string) { b.u32(uint32(len(s))); *b = append(*b, s...) }
func (b *wbuf) dict(m map[string]string) {
	if m == nil {
		*b = append(*b, 0)
		return
	}
	*b = append(*b, 1)
	b.u32(uint32(len(m)))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		b.str(k)
		b.str(m[k])
	}
}
func (b *wbuf) link(r bsync.Record) {
	b.str(r.Issue)
	b.str(r.ForgeID)
	b.str(r.Number)
	b.str(r.URL)
	b.str(string(r.Forge))
}

// encodeKept is the file for recs under sum.
// spike: u32 offsets cap the file at 4 GiB; no check.
func encodeKept(sum string, recs map[string][]bsync.Record) []byte {
	ids := slices.Sorted(maps.Keys(recs))
	var idsSec, links, full, index wbuf
	for _, id := range ids {
		rs := recs[id]
		links.str(id)
		links.u32(uint32(len(rs)))
		for _, r := range rs {
			links.link(r)
		}
		off := len(full)
		full.u32(uint32(len(rs)))
		for _, r := range rs {
			full.link(r)
			full.dict(r.Seen)
			full.dict(r.Posted)
		}
		index.u32(uint32(len(idsSec)))
		index.u32(uint32(len(id)))
		index.u32(uint32(off))
		index.u32(uint32(len(full) - off))
		index.u32(crc32.ChecksumIEEE(full[off:]))
		index.u32(0)
		idsSec = append(idsSec, id...)
	}
	var tail wbuf // sum, repo
	tail.str(sum)
	tail.str(repoWalk(recs))
	indexBase := headerSize + len(tail)
	idsBase := indexBase + len(index)
	linksBase := idsBase + len(idsSec)
	fullBase := linksBase + len(links)
	end := fullBase + len(full)
	out := make(wbuf, 0, end)
	out = append(out, keptMagic...)
	out.u32(keptVersion)
	out.u32(0) // the head's crc, below
	out.u32(crc32.ChecksumIEEE(links))
	out.u32(uint32(len(ids)))
	for _, v := range []int{indexBase, idsBase, linksBase, fullBase, end} {
		out.u32(uint32(v))
	}
	out = append(out, tail...)
	out = append(out, index...)
	out = append(out, idsSec...)
	out = append(out, links...)
	out = append(out, full...)
	binary.LittleEndian.PutUint32(out[8:], crc32.ChecksumIEEE(out[12:linksBase]))
	return out
}

// rbuf reads a block, every read bounds-checked: a short one sets bad.
type rbuf struct {
	b   []byte
	bad bool
}

func (r *rbuf) u32() uint32 {
	if len(r.b) < 4 {
		r.bad = true
		return 0
	}
	v := binary.LittleEndian.Uint32(r.b)
	r.b = r.b[4:]
	return v
}

func (r *rbuf) str() string {
	n := r.u32()
	if r.bad || uint64(n) > uint64(len(r.b)) {
		r.bad = true
		return ""
	}
	s := string(r.b[:n])
	r.b = r.b[n:]
	return s
}

// count is a u32 count of items at least min bytes each: one larger
// than the bytes left is bad, never a huge allocation.
func (r *rbuf) count(min int) int {
	n := r.u32()
	if r.bad || uint64(n)*uint64(min) > uint64(len(r.b)) {
		r.bad = true
		return 0
	}
	return int(n)
}

func (r *rbuf) dict() map[string]string {
	if len(r.b) < 1 {
		r.bad = true
		return nil
	}
	set := r.b[0]
	r.b = r.b[1:]
	if set == 0 {
		return nil
	}
	if set != 1 {
		r.bad = true
		return nil
	}
	n := r.count(8)
	m := make(map[string]string, n)
	for range n {
		k := r.str()
		m[k] = r.str()
	}
	return m
}

func (r *rbuf) link() bsync.Record {
	var rec bsync.Record
	rec.Issue, rec.ForgeID, rec.Number, rec.URL = r.str(), r.str(), r.str(), r.str()
	rec.Forge = kernel.ID(r.str())
	return rec
}

// keptIndex is an open kept file: its header and index read and checked,
// its sections read on demand.
type keptIndex struct {
	f                                            io.ReaderAt
	close                                        func() error
	n                                            int
	repo                                         string
	crcLinks                                     uint32
	indexBase, idsBase, linksBase, fullBase, end int
	head                                         []byte // [0, linksBase)
}

// openKept reads f's header, index and ids (size bytes long), for sum.
// spike: it reads, CRCs and sort-checks the whole index and ids (~1.3 MB
// on 20k issues) on each open, so show isn't a pure seek; a landing reads
// the index's probes alone and checks the found entry.
func openKept(f io.ReaderAt, size int64, sum string) (*keptIndex, error) {
	var h [headerSize]byte
	if size < headerSize {
		return nil, errBadKept
	}
	if _, err := f.ReadAt(h[:], 0); err != nil {
		return nil, errBadKept
	}
	le := binary.LittleEndian
	if string(h[:4]) != keptMagic || le.Uint32(h[4:]) != keptVersion {
		return nil, errBadKept
	}
	k := &keptIndex{f: f, crcLinks: le.Uint32(h[12:]), n: int(le.Uint32(h[16:])),
		indexBase: int(le.Uint32(h[20:])), idsBase: int(le.Uint32(h[24:])), linksBase: int(le.Uint32(h[28:])),
		fullBase: int(le.Uint32(h[32:])), end: int(le.Uint32(h[36:]))}
	if int64(k.end) != size || headerSize > k.indexBase || k.indexBase > k.idsBase || k.idsBase > k.linksBase ||
		k.linksBase > k.fullBase || k.fullBase > k.end || uint64(k.n)*entrySize != uint64(k.idsBase-k.indexBase) {
		return nil, errBadKept
	}
	k.head = make([]byte, k.linksBase)
	if _, err := f.ReadAt(k.head, 0); err != nil || crc32.ChecksumIEEE(k.head[12:]) != le.Uint32(h[8:]) {
		return nil, errBadKept
	}
	r := rbuf{b: k.head[headerSize:k.indexBase]}
	got, repo := r.str(), r.str()
	if r.bad || len(r.b) != 0 || got != sum {
		return nil, errBadKept
	}
	k.repo = repo
	ids := k.head[k.idsBase:]
	for i := range k.n { // ids in bounds and sorted: the binary search's
		e := k.entry(i)
		if uint64(e[0])+uint64(e[1]) > uint64(len(ids)) || uint64(e[2])+uint64(e[3]) > uint64(k.end-k.fullBase) ||
			(i > 0 && string(k.idb(i-1)) >= string(k.idb(i))) {
			return nil, errBadKept
		}
	}
	return k, nil
}

func (k *keptIndex) entry(i int) [5]uint32 {
	b := k.head[k.indexBase+i*entrySize:]
	le := binary.LittleEndian
	return [5]uint32{le.Uint32(b), le.Uint32(b[4:]), le.Uint32(b[8:]), le.Uint32(b[12:]), le.Uint32(b[16:])}
}

func (k *keptIndex) idb(i int) []byte {
	e := k.entry(i)
	return k.head[k.idsBase+int(e[0]) : k.idsBase+int(e[0])+int(e[1])]
}

// full is one issue's records, Seen and Posted with them: one read.
func (k *keptIndex) full(id string) ([]bsync.Record, error) {
	i := sort.Search(k.n, func(i int) bool { return string(k.idb(i)) >= id })
	if i == k.n || string(k.idb(i)) != id {
		return nil, nil
	}
	e := k.entry(i)
	b := make([]byte, e[3])
	if _, err := k.f.ReadAt(b, int64(k.fullBase)+int64(e[2])); err != nil || crc32.ChecksumIEEE(b) != e[4] {
		return nil, errBadKept
	}
	r := rbuf{b: b}
	n := r.count(21)
	rs := make([]bsync.Record, n)
	for j := range rs {
		rs[j] = r.link()
		rs[j].Seen, rs[j].Posted = r.dict(), r.dict()
	}
	if r.bad || len(r.b) != 0 {
		return nil, errBadKept
	}
	return rs, nil
}

// links are every issue's records without Seen and Posted: one read of
// the links section.
func (k *keptIndex) links() (map[string][]bsync.Record, error) {
	b := make([]byte, k.fullBase-k.linksBase)
	if _, err := k.f.ReadAt(b, int64(k.linksBase)); err != nil || crc32.ChecksumIEEE(b) != k.crcLinks {
		return nil, errBadKept
	}
	r := rbuf{b: b}
	out := make(map[string][]bsync.Record, k.n)
	for range k.n {
		id := r.str()
		rs := make([]bsync.Record, r.count(20))
		for j := range rs {
			rs[j] = r.link()
		}
		out[id] = rs
	}
	if r.bad || len(r.b) != 0 {
		return nil, errBadKept
	}
	return out, nil
}

// all are every issue's records, whole: what the server keeps.
// spike: one ReadAt per issue; one read of the full section is cheaper.
func (k *keptIndex) all() (map[string][]bsync.Record, error) {
	out := make(map[string][]bsync.Record, k.n)
	for i := range k.n {
		id := string(k.idb(i))
		rs, err := k.full(id)
		if err != nil {
			return nil, err
		}
		out[id] = rs
	}
	return out, nil
}

// openKeptFile opens the file at p for sum; the file stays open while
// the process reads it.
// spike: a CLI process never closes it (it exits); the server reads it
// whole and closes it.
func openKeptFile(p, sum string) (*keptIndex, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err == nil {
		var k *keptIndex
		if k, err = openKept(f, st.Size(), sum); err == nil {
			k.close = f.Close
			return k, nil
		}
	}
	f.Close()
	return nil, err
}
