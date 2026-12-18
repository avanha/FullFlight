package server

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/avanha/fullflight/internal/decoder"
	"github.com/avanha/fullflight/internal/store"
)

// A long message is sent in blocks of up to about 220 characters, and airframes.io usually also gives it joined up under the last
// block (see foldParts). When it does not, the blocks are all there is, and the later ones are undecodable on their own: they have
// no header. assembleBlocks joins them here, for reading, into a message of its own (a negative id: it is not a row). Only a run
// of blocks with nothing missing is joined: the block numbers go round 0-9 or A-Z, so a skipped number means a block we never heard,
// and joining across it would run unrelated data together.
const (
	blockGap  = 90 * time.Second // blocks of one message come seconds apart
	blockFull = 150              // a block shorter than this ends its message
)

// nextBlock is the block number that follows b, ok false for one we do not know the order of.
func nextBlock(b string) (string, bool) {
	if len(b) != 1 {
		return "", false
	}
	switch c := b[0]; {
	case c >= '0' && c < '9', c >= 'A' && c < 'Z':
		return string(c + 1), true
	case c == '9':
		return "0", true
	case c == 'Z':
		return "A", true
	}
	return "", false
}

// assembleBlocks returns the messages that can be put together from blocks that no joined copy covers. ms are the messages as stored.
func assembleBlocks(ms []store.Message) []store.Message {
	partOf, parts := foldParts(ms)
	lenByID := make(map[int64]int, len(ms))
	for _, m := range ms {
		lenByID[m.ID] = len(foldText(m.Text))
	}
	isJoinedCopy := func(id int64) bool {
		for _, pid := range parts[id] {
			if lenByID[pid] < lenByID[id] {
				return true
			}
		}
		return false
	}
	groups := map[string][]store.Message{}
	seqGroups := map[string][]store.Message{}
	for _, m := range ms {
		if m.MsgNum == "" || partOf[m.ID] != 0 || isJoinedCopy(m.ID) {
			continue
		}
		if seq := msgSeq(m.MsgNum); len(seq) == 3 && len(m.MsgNum) == 4 {
			// VDL2 4-char downlink message number (D49A, D49B, ...): different stations may catch different blocks.
			k := strings.Join([]string{m.Hex, m.Label, seq}, "/")
			seqGroups[k] = append(seqGroups[k], m)
			continue
		}
		if m.BlockID == "" {
			continue
		}
		k := strings.Join([]string{m.Hex, m.Station, m.MsgNum, m.Label}, "/")
		groups[k] = append(groups[k], m)
	}
	var out []store.Message
	for _, g := range groups {
		sort.Slice(g, func(i, j int) bool { return g[i].T.Before(g[j].T) || g[i].T.Equal(g[j].T) && g[i].ID < g[j].ID })
		start := 0
		for i := 1; i <= len(g); i++ {
			if i < len(g) {
				prev := g[i-1]
				if next, ok := nextBlock(prev.BlockID); ok && next == g[i].BlockID && g[i].T.Sub(prev.T) <= blockGap && len(prev.Text) >= blockFull {
					continue
				}
			}
			if i-start >= 2 {
				if v, ok := joinBlocks(g[start:i]); ok {
					out = append(out, v)
				}
			}
			start = i
		}
	}
	for _, g := range seqGroups {
		sort.Slice(g, func(i, j int) bool { return g[i].T.Before(g[j].T) || g[i].T.Equal(g[j].T) && g[i].ID < g[j].ID })
		// Split into time clusters (a 3-char sequence can wrap hours later), then deduplicate by block letter.
		cStart := 0
		for i := 1; i <= len(g); i++ {
			if i < len(g) && g[i].T.Sub(g[i-1].T) <= foldWithin {
				continue
			}
			out = append(out, assembleSeqCluster(g[cStart:i])...)
			cStart = i
		}
	}
	return out
}

// assembleSeqCluster joins contiguous block-letter runs (A->B->C...) from one VDL2 message sequence cluster,
// picking one copy per block letter when multiple stations heard the same block.
func assembleSeqCluster(cluster []store.Message) []store.Message {
	byLetter := map[byte]store.Message{}
	for _, m := range cluster {
		ch := m.MsgNum[3]
		cur, ok := byLetter[ch]
		// Prefer the copy without #DFB (cleaner text), else the longer/earlier one.
		if !ok || (strings.HasPrefix(cur.Text, "#DFB") && !strings.HasPrefix(m.Text, "#DFB")) ||
			(strings.HasPrefix(cur.Text, "#DFB") == strings.HasPrefix(m.Text, "#DFB") && len(m.Text) > len(cur.Text)) {
			byLetter[ch] = m
		}
	}
	letters := make([]byte, 0, len(byLetter))
	for ch := range byLetter {
		letters = append(letters, ch)
	}
	sort.Slice(letters, func(i, j int) bool { return letters[i] < letters[j] })
	var out []store.Message
	start := 0
	for i := 1; i <= len(letters); i++ {
		if i < len(letters) {
			prev, cur := byLetter[letters[i-1]], byLetter[letters[i]]
			prevLen := len(strings.TrimPrefix(prev.Text, "#DFB"))
			d := cur.T.Sub(prev.T)
			if letters[i] == letters[i-1]+1 && d >= -blockGap && d <= blockGap && prevLen >= blockFull {
				continue
			}
		}
		if i-start >= 2 {
			run := make([]store.Message, 0, i-start)
			for _, ch := range letters[start:i] {
				run = append(run, byLetter[ch])
			}
			if v, ok := joinBlocks(run); ok {
				out = append(out, v)
			}
		}
		start = i
	}
	return out
}

// joinBlocks makes one message of a run of blocks and reads it.
func joinBlocks(run []store.Message) (store.Message, bool) {
	first, last := run[0], run[len(run)-1]
	stripDFB := strings.HasPrefix(first.Text, "#DFB")
	var text strings.Builder
	for _, b := range run {
		s := b.Text
		if stripDFB || strings.HasPrefix(s, "#DFB") {
			s = strings.ReplaceAll(s, "#DFB", "")
		}
		text.WriteString(s)
	}
	dir := decoder.Unknown
	switch first.Direction {
	case "up":
		dir = decoder.Uplink
	case "down":
		dir = decoder.Downlink
	}
	res, err := decoder.Decode(decoder.Message{Label: first.Label, Dir: dir, Text: text.String(), Flight: first.AFFlight})
	if err != nil {
		return store.Message{}, false
	}
	v := store.Message{
		ID: -first.ID, Hex: first.Hex, T: last.T, Label: first.Label, MsgNum: last.MsgNum, Direction: first.Direction, SourceType: first.SourceType,
		Station: first.Station, Freq: first.Freq, Text: text.String(), RxCount: 1, BlockID: last.BlockID,
		Kind: string(res.Kind), Tail: res.Identity.Tail, Callsign: res.Identity.Callsign, Flight: res.Identity.Flight, Summary: res.Summary, Detail: res.Text,
		AFTail: first.AFTail, AFFlight: first.AFFlight,
	}
	return v, true
}

// acmsPartRe matches an Airbus ACMS header carrying a sequence id and part/total count:
// A321,036757,1,2,TB000000/... or A321,036757,2,2,TB000000/... (with optional #DFB prefix).
var acmsPartRe = regexp.MustCompile(`^(?:#DFB)?(A3\d\d),(\d+),(\d+),(\d+),(TB\w+)/`)

// assembleACMSParts joins multi-part Airbus ACMS reports (e.g. REP026 part 1/2 and part 2/2)
// that share an aircraft, sequence number and trigger within foldWithin. Each joined message gets
// a negative ID and folds the individual parts (and any sub-blocks already folded under them)
// underneath it in partOf/parts.
func assembleACMSParts(ms []store.Message, partOf map[int64]int64, parts map[int64][]int64) []store.Message {
	type key struct {
		hex, aircraft, seq, trigger string
		total                       int
	}
	minID := int64(0)
	byKey := map[key]map[int]store.Message{}
	for _, m := range ms {
		if m.ID < minID {
			minID = m.ID
		}
		if partOf[m.ID] != 0 || m.Label != "H1" {
			continue
		}
		h := acmsPartRe.FindStringSubmatch(strings.TrimSpace(m.Text))
		if h == nil {
			continue
		}
		p, _ := strconv.Atoi(h[3])
		total, _ := strconv.Atoi(h[4])
		if total < 2 || p < 1 || p > total {
			continue
		}
		k := key{m.Hex, h[1], h[2], h[5], total}
		if byKey[k] == nil {
			byKey[k] = map[int]store.Message{}
		}
		// Keep the longest copy of each part (shorter copies are individual ACARS blocks).
		if cur, ok := byKey[k][p]; !ok || len(m.Text) > len(cur.Text) {
			byKey[k][p] = m
		}
	}
	at := map[int64]time.Time{}
	for _, m := range ms {
		at[m.ID] = m.T
	}
	var out []store.Message
	for k, pm := range byKey {
		if len(pm) != k.total {
			continue
		}
		first, last := pm[1], pm[k.total]
		if d := last.T.Sub(first.T); d < -foldWithin || d > foldWithin {
			continue
		}
		var text strings.Builder
		var ids []int64
		for p := 1; p <= k.total; p++ {
			m := pm[p]
			ids = append(ids, m.ID)
			s := strings.TrimSpace(strings.ReplaceAll(m.Text, "\r", ""))
			if strings.Contains(s, "#DFB") {
				s = strings.ReplaceAll(s, "#DFB", "")
			}
			if p > 1 {
				if h := acmsPartRe.FindString(s); h != "" {
					s = s[len(h):]
				}
			}
			text.WriteString(s)
		}
		res, err := decoder.Decode(decoder.Message{Label: first.Label, Dir: decoder.Downlink, Text: text.String(), Flight: first.AFFlight})
		if err != nil {
			continue
		}
		newID := -first.ID
		if first.ID < 0 {
			minID--
			newID = minID
		}
		v := store.Message{
			ID: newID, Hex: first.Hex, T: last.T, At: first.At, AtBasis: first.AtBasis,
			Label: first.Label, MsgNum: first.MsgNum, Direction: first.Direction, SourceType: first.SourceType,
			Station: first.Station, Freq: first.Freq, Text: text.String(), RxCount: 1, BlockID: last.BlockID,
			Kind: string(res.Kind), Tail: res.Identity.Tail, Callsign: res.Identity.Callsign, Flight: res.Identity.Flight,
			Summary: res.Summary, Detail: res.Text, AFTail: first.AFTail, AFFlight: first.AFFlight,
		}
		for _, id := range ids {
			// If a part was itself an assembled block run, bring its real underlying blocks directly under v.
			if id < 0 {
				partOf[id] = v.ID
				for _, sub := range parts[id] {
					partOf[sub] = v.ID
					parts[v.ID] = append(parts[v.ID], sub)
				}
				delete(parts, id)
				continue
			}
			partOf[id] = v.ID
			parts[v.ID] = append(parts[v.ID], id)
			for _, sub := range parts[id] {
				partOf[sub] = v.ID
				parts[v.ID] = append(parts[v.ID], sub)
			}
			delete(parts, id)
		}
		sort.Slice(parts[v.ID], func(i, j int) bool {
			a, b := parts[v.ID][i], parts[v.ID][j]
			return at[a].Before(at[b]) || at[a].Equal(at[b]) && a < b
		})
		out = append(out, v)
	}
	return out
}

// assembleAndFold runs the full block-assembly, shorter-copy folding, and multi-part ACMS joining
// pipeline on ms, returning the enriched slice (oldest first) together with partOf and parts maps.
func assembleAndFold(ms []store.Message) ([]store.Message, map[int64]int64, map[int64][]int64) {
	if assembled := assembleBlocks(ms); len(assembled) > 0 {
		ms = append(ms, assembled...)
		sort.SliceStable(ms, func(i, j int) bool { return ms[i].T.Before(ms[j].T) })
	}
	partOf, parts := foldParts(ms)
	if acmsJoined := assembleACMSParts(ms, partOf, parts); len(acmsJoined) > 0 {
		ms = append(ms, acmsJoined...)
		sort.SliceStable(ms, func(i, j int) bool { return ms[i].T.Before(ms[j].T) })
	}
	return ms, partOf, parts
}
