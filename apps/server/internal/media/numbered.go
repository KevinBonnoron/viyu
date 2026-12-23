package media

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unsafe"
)

// A finished playlist lists the same resources each time it is read, so they are addressed as the sealed address of the
// playlist and their number in it. A token of its own for each segment made the playlist of a two-hour video 3 MB of
// incompressible text, and a player reads several before the first frame; the repeated address compresses to nothing.
const numberedPrefix = "n"

type address struct{ url, semantic string }

// tokenSize is what an address takes in a token, where some characters are escaped to six bytes.
func (a address) tokenSize() int {
	encoded, _ := json.Marshal([]string{a.url, a.semantic})
	return len(encoded)
}

// layout is a finished playlist worked out once: its numbered resources, and its text with a mark in the place of each.
type layout struct {
	addresses []address
	// widest is the address that makes the longest token.
	widest address
	text   string
	// size is the memory it holds: an address resolved against a long base can be far longer than its line.
	size int
}

const (
	numberedMark = "\x00"
	// retainedMark surrounds the address and the semantic of a resource kept by its own id.
	retainedMark = "\x01"
)

func numberedID(index int, playlist string) string {
	return numberedPrefix + strconv.Itoa(index) + "." + playlist
}

func splitNumbered(id string) (index int, playlist string, ok bool) {
	rest, ok := strings.CutPrefix(id, numberedPrefix)
	if !ok {
		return 0, "", false
	}
	number, playlist, ok := strings.Cut(rest, ".")
	if !ok {
		return 0, "", false
	}
	index, err := strconv.Atoi(number)
	return index, playlist, err == nil && index >= 0
}

// layOut answers a layout without addresses when the resources of the playlist need tokens of their own.
func layOut(data []byte, base *url.URL) layout {
	if bytes.ContainsAny(data, numberedMark+retainedMark) {
		return layout{}
	}
	var found []address
	var widest address
	size, widestSize := 0, 0
	failed := false
	text := rewriteLines(data, base, func(raw, semantic string, retained bool) string {
		remote, err := resolveResource(base, raw)
		if err != nil {
			failed = true
			return ""
		}
		if retained {
			return retainedMark + remote + retainedMark + semantic + retainedMark
		}
		item := address{url: remote, semantic: semantic}
		if tokenSize := item.tokenSize(); tokenSize > widestSize {
			widest, widestSize = item, tokenSize
		}
		found = append(found, item)
		size += len(remote) + len(semantic)
		return numberedMark
	})
	if failed {
		return layout{}
	}
	return layout{addresses: found, widest: widest, text: text, size: size + len(text) + cap(found)*int(unsafe.Sizeof(address{}))}
}

// writeNumbered is the text of a playlist with its resources numbered within sealed, its address.
func (p *Proxy) writeNumbered(key Key, found *entry, list layout, source, parent, sealed string) string {
	before, after := p.resourcePath(key, source)
	var result strings.Builder
	result.Grow(len(list.text) + len(list.addresses)*(len(before)+len(sealed)+len(after)+8))
	next := 0
	for rest := list.text; rest != ""; {
		at := strings.IndexAny(rest, numberedMark+retainedMark)
		if at < 0 {
			result.WriteString(rest)
			break
		}
		result.WriteString(rest[:at])
		result.WriteString(before)
		if rest[at:at+1] == numberedMark {
			result.WriteString(numberedID(next, sealed))
			next++
			rest = rest[at+1:]
		} else {
			parts := strings.SplitN(rest[at+1:], retainedMark, 3)
			result.WriteString(found.retain(parts[0], parent, parts[1]))
			rest = parts[2]
		}
		result.WriteString(after)
	}
	return result.String()
}

// numberedText is the text of a finished variant playlist; it answers false when its resources need tokens of their own. A
// playlist too large to keep is one of those: it would be downloaded again for each of its segments.
func (p *Proxy) numberedText(key Key, found *entry, remote string, list *body, source, parent string) (string, bool) {
	laid := list.laid
	if parent == "" || len(laid.addresses) == 0 || !p.bodies.fits(bodyKey{scope: found.scope, url: remote}, list) {
		return "", false
	}
	parentSemantic := found.variantSemantic(parent)
	// resolveNumbered seals each resource when it is asked for: one that cannot be must be known before it is listed.
	if _, err := p.tokens.seal(resourceToken{
		URL: laid.widest.url, Parent: parent, ParentSemantic: parentSemantic, Semantic: laid.widest.semantic, Scope: found.scope, Generation: math.MaxUint64,
	}); err != nil {
		return "", false
	}
	sealed, err := p.tokens.seal(resourceToken{
		URL: remote, Parent: parent, ParentSemantic: parentSemantic, Scope: found.scope, Generation: found.generation.id, Count: len(laid.addresses),
	})
	if err != nil {
		return "", false
	}
	return p.writeNumbered(key, found, laid, source, parent, sealed), true
}

// resolveNumbered turns a numbered address into the token its resource would have had. The playlist is read again when it left
// memory, and found again through its variant when its own signature lapsed.
func (p *Proxy) resolveNumbered(ctx context.Context, key Key, source string, found *entry, index int, playlist string) (*entry, string, error) {
	token, ok := p.tokens.openIn(found.scope, playlist)
	if !ok || index >= token.Count {
		return nil, "", errResourceExpired()
	}
	remote, generation := token.URL, token.Generation
	// The address sealed in the token may have lapsed since: the one its variant was recovered at comes first.
	if variant, ok := found.resources.get(token.Parent); ok && variant.generation == found.generation {
		remote, generation = variant.url, found.generation.id
	}
	list, err := p.finishedPlaylist(ctx, key, found, remote)
	// What the variant was last found at may have lapsed too: refused as well, it is looked up in a fresh manifest.
	for attempt := 0; attempt < 2 && errors.Is(err, errPlaylistRefused); attempt++ {
		if _, known := found.resources.get(token.Parent); !known {
			if token.ParentSemantic == "" {
				return nil, "", errResourceExpired()
			}
			found.resources.rememberIfAbsent(resource{id: token.Parent, semantic: token.ParentSemantic, generation: &staleGeneration, retained: true})
		}
		if found, remote, err = p.recoverResource(ctx, key, source, found, token.Parent, remote); err != nil {
			return nil, "", err
		}
		generation = found.generation.id
		list, err = p.finishedPlaylist(ctx, key, found, remote)
	}
	if err != nil {
		return nil, "", upstreamUnavailable()
	}
	if len(list.laid.addresses) != token.Count {
		return nil, "", errResourceExpired()
	}
	item := list.laid.addresses[index]
	// The same address must name the same resource each time, so that what was recovered for it is found again.
	nonce := sha256.Sum256(fmt.Appendf(nil, "%d\x00%d\x00%s", generation, index, playlist))
	id, err := p.tokens.sealWith(nonce[:], resourceToken{
		URL: item.url, Parent: token.Parent, ParentSemantic: token.ParentSemantic, Semantic: item.semantic,
		Scope: token.Scope, Generation: generation,
	})
	if err != nil {
		return nil, "", errResourceExpired()
	}
	return found, id, nil
}

func (p *Proxy) finishedPlaylist(ctx context.Context, key Key, found *entry, remote string) (*body, error) {
	cacheKey := bodyKey{scope: found.scope, url: remote}
	if kept, ok := p.bodies.get(cacheKey); ok && kept.playlist != nil {
		return kept, nil
	}
	base, data, err := p.fetchPlaylist(ctx, key, found, remote)
	if err != nil {
		return nil, err
	}
	if !finished(data) {
		return nil, upstreamUnavailable()
	}
	list := playlistBody(base, data)
	p.bodies.put(cacheKey, list)
	return list, nil
}

func acceptsGzip(header string) bool {
	accepted := false
	for part := range strings.SplitSeq(header, ",") {
		coding, parameters, _ := strings.Cut(part, ";")
		coding = strings.TrimSpace(coding)
		if coding != "*" && !strings.EqualFold(coding, "gzip") {
			continue
		}
		allowed := true
		if name, value, ok := strings.Cut(parameters, "="); ok && strings.EqualFold(strings.TrimSpace(name), "q") {
			quality, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			allowed = err == nil && quality > 0
		}
		if coding != "*" {
			return allowed
		}
		accepted = allowed
	}
	return accepted
}

func writeText(w http.ResponseWriter, r *http.Request, text string) error {
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Vary", "Accept-Encoding")
	if !acceptsGzip(r.Header.Get("Accept-Encoding")) {
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, text); err != nil {
			abort()
		}
		return nil
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.WriteHeader(http.StatusOK)
	compressed, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(compressed, text); err != nil {
		abort()
	}
	if err := compressed.Close(); err != nil {
		abort()
	}
	return nil
}
