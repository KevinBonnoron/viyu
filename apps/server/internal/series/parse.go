// Package series infers the series a channel's videos belong to from their titles, orders their episodes
// and stores them. Inference is pure (it reads titles, never the network) and requires an explicit
// delimiter or episode marker: there is no common-prefix fallback, so unrelated recurring topics never
// become an invented series. The series name comes from the segment that carries the marker: before it
// ("Series #5 | Title"), after a pipe ("Title | Series"), between paired dashes ("Title -Series- [Tag]")
// or the numbered segment after a spaced dash or bullet ("Episode title • Series (Partie 5)"). A video
// that only ends in "• Series", with no marker, names no series itself; Infer attaches it as episode 1 to a
// series that starts at episode 2 when it is the only such video (see attachOpener).
package series

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Parsed is what one title says about its series.
type Parsed struct {
	Name    string
	Episode *float64
	Season  *int
}

var (
	pairedSeries   = regexp.MustCompile(`(?:^|\s)[-–—]\s*(.+?)\s*[-–—]\s*(?:\[[^\]]*\]\s*)*$`)
	titleSeparator = regexp.MustCompile(`\s+[-–—•]\s+`)
	trailingNote   = regexp.MustCompile(`\s*\[[^\]]*\]\s*$`)
	closedGroup    = regexp.MustCompile(`[(\[]([^()\[\]]*)[)\]]`)
	seasonCompact  = regexp.MustCompile(`(?i)(?:^|[\s|:–—(\[-])s([0-9]{1,2})[\s._-]*(?:episode|épisode|ep|ép|e)[\s._-]*([0-9]{1,3})\b`)
	seasonWords    = regexp.MustCompile(`(?i)(?:^|[\s|:–—-])(?:season|saison)\s*([0-9]{1,2})[\s.,:|–—-]*(?:episode|épisode|epis|épis|ep|ép)[\s.:-]*([0-9]{1,3})\b`)
	episodeMarker  = regexp.MustCompile(`(?i)(?:^|[\s|:–—(\[-])(?:episode|épisode|epis|épis|ep|ép|n[°º])[\s.:-]*(?:n[°ºo]\s*)?([0-9]{1,3}(?:\.[0-9]+)?)\b`)
	partMarker     = regexp.MustCompile(`(?i)(?:^|[\s|:–—(\[-])(?:partie|part|pt|chapitre|chapter)[\s.:-]*#?\s*([0-9]{1,3}(?:\.[0-9]+)?)\b`)
	hashEpisode    = regexp.MustCompile(`#\s*([0-9]{1,3}(?:\.[0-9]+)?)\b`)
	wrappedEpisode = regexp.MustCompile(`[\[(]([0-9]{1,3}(?:\.[0-9]+)?)[\])](?:\s*(?:[-–—|｜•/:]|$))`)
	// "#1 in the world", "n°1 mondial": a ranking, not an episode.
	rankSuffix = regexp.MustCompile(`(?i)^\s*(?:in\s+(?:the\s+)?(?:world|us|uk|usa|france)\b|worldwide|globally|mondial|dans\s+le\s+monde|en\s+france|on\s+(?:steam|twitch|youtube|the\s+charts?)\b)`)
	// "Top 10": a list's length, never a series.
	topList     = regexp.MustCompile(`^top [0-9]+$`)
	videoFormat = regexp.MustCompile(`^(?:let ?s play|gameplay|playthrough|walkthrough|full game)(?: (?:fr|vf|vostfr|français|english|4k|hd|60fps))*$`)
	// A discovery qualifier — (découverte), (first look)… — names the pilot of the series rather
	// than a series of its own: the creator's first video of a game he then numbers.
	pilotQualifier = regexp.MustCompile(`(?i)^(.*?)\s*\((?:découverte|first\s+look|d[ée]mo|preview|playtest|early\s+access)\)\s*$`)
	// A colon continues with the episode's own title ("#100 : 100 minutes."),
	// not with a second number of a range.
	numberRange = regexp.MustCompile(`(?i)^\s*(?:[-–—/&+.,]|\bet\b|\band\b)\s*[0-9]`)
)

// Parser reads titles. It is built once, holds no state that changes and is safe for concurrent use.
type Parser struct {
	// reserved are the normalized names no series may carry: the platforms' own names, which creators
	// put in titles as hashtags or channel plugs.
	reserved map[string]bool
}

// NewParser returns a parser that refuses the given names (the display names of the platforms) as series
// names, on top of the generic words that name no series ("gameplay", "live"…).
func NewParser(reservedNames []string) *Parser {
	p := &Parser{reserved: make(map[string]bool, len(reservedNames))}
	for _, name := range reservedNames {
		if normalized := normalizedName(name); normalized != "" {
			p.reserved[normalized] = true
		}
	}
	return p
}

// Parse reads the series a title names: its name and, when the title has them, the episode and the
// season. ok is false when the title names no series.
func (p *Parser) Parse(title string) (Parsed, bool) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Parsed{}, false
	}
	label, explicit := p.label(title)
	name, episode, season := label.number()
	if explicit {
		name = stripNotes(name)
		if onlyTags(name) {
			return Parsed{}, false
		}
		if episode == nil && label.formatEpisode == nil {
			// Paired delimiters often put the number before/after the series label.
			_, episode, season = numberIn(title)
		}
	} else if name == title {
		return Parsed{}, false
	}
	name = trimName(name)
	for trailingNote.MatchString(name) {
		name = strings.TrimSpace(trailingNote.ReplaceAllString(name, ""))
	}
	// A discovery qualifier names the first video of the series, not a series of its own:
	// "… | Balatro (découverte)" is the pilot of "Balatro". It keeps no episode number.
	if episode == nil && season == nil {
		if pilot := pilotQualifier.FindStringSubmatch(name); pilot != nil {
			name = trimName(pilot[1])
		}
	}
	name = trimName(name)
	if !p.validName(name) {
		return Parsed{}, false
	}
	return Parsed{Name: name, Episode: episode, Season: season}, true
}

type seriesLabel struct {
	text          string
	formatEpisode *float64
	formatSeason  *int
}

func (l seriesLabel) number() (string, *float64, *int) {
	name, episode, season := numberIn(l.text)
	if name == l.text {
		return name, l.formatEpisode, l.formatSeason
	}
	if l.formatEpisode == nil {
		return name, episode, season
	}
	if episode == nil || *episode != *l.formatEpisode || (season != nil && l.formatSeason != nil && *season != *l.formatSeason) {
		return name, nil, nil
	}
	if season == nil {
		season = l.formatSeason
	}
	return name, episode, season
}

func (p *Parser) label(title string) (seriesLabel, bool) {
	if match := pairedSeries.FindStringSubmatch(title); match != nil {
		return seriesLabel{text: match[1]}, true
	}
	if parts := splitPipes(title); len(parts) > 1 {
		return p.pipeLabel(parts), true
	}
	if label, ok := p.groupLabel(title); ok {
		return seriesLabel{text: label}, true
	}
	if parts := splitTitle(title); len(parts) > 1 {
		suffix := parts[len(parts)-1]
		if rest, episode, season := numberIn(suffix); episode != nil && trimName(rest) != "" {
			if videoFormat.MatchString(normalizedName(rest)) {
				prefix := strings.TrimSpace(strings.TrimSuffix(title, suffix))
				return seriesLabel{strings.TrimSpace(strings.TrimRight(prefix, "-–—•")), episode, season}, true
			}
			return seriesLabel{text: suffix}, true
		}
	}
	return seriesLabel{text: title}, false
}

type endGroup struct{ content, outside string }

// endGroups lists the groups a title ends with, last first. Only other groups, emoji and tags may follow
// them: "Chapter (Game - BONUS #1) (Let's Play) 🔥".
func endGroups(title string) []endGroup {
	var found []endGroup
	groups := closedGroup.FindAllStringSubmatchIndex(title, -1)
	for i := len(groups) - 1; i >= 0; i-- {
		group := groups[i]
		if !tailNoise(title[group[1]:]) {
			break
		}
		found = append(found, endGroup{
			content: strings.TrimSpace(title[group[2]:group[3]]),
			outside: title[:group[0]] + " " + title[group[1]:],
		})
	}
	return found
}

func tailNoise(tail string) bool {
	tail = closedGroup.ReplaceAllString(tail, " ")
	tail = strings.Map(func(r rune) rune {
		if decoration(r) || (unicode.IsPunct(r) && r != '#' && r != '!' && r != '_') {
			return ' '
		}
		return r
	}, tail)
	tail = strings.TrimSpace(tail)
	return tail == "" || onlyTags(tail)
}

// groupLabel takes a group the title ends with, when it holds a numbered name, as the whole label, dashes
// included: "Episode title (Let's play Game - BONUS #1)". A marker outside the group stays the episode's.
func (p *Parser) groupLabel(title string) (string, bool) {
	for _, group := range endGroups(title) {
		rest, number, _ := numberIn(group.content)
		if number == nil || !p.validName(trimName(rest)) {
			continue
		}
		if outside, _, _ := numberIn(group.outside); outside != group.outside {
			continue
		}
		return group.content, true
	}
	return "", false
}

// splitTitle ignores the spaced dashes and bullets inside a parenthesised or bracketed group: they belong to
// its text ("(Let's play Game - BONUS #1)").
func splitTitle(title string) []string {
	groups := closedGroup.FindAllStringIndex(title, -1)
	var parts []string
	start := 0
	for _, sep := range titleSeparator.FindAllStringIndex(title, -1) {
		inside := false
		for _, group := range groups {
			if sep[0] > group[0] && sep[1] < group[1] {
				inside = true
				break
			}
		}
		if inside {
			continue
		}
		parts = append(parts, title[start:sep[0]])
		start = sep[1]
	}
	return append(parts, title[start:])
}

// pipeLabel picks the segment of a pipe-separated title that names the series. A segment that carries
// an episode marker with a name before it names the series ("Outer Wilds #5 | The Next Planet"). A
// marker standing alone belongs to the segment before it ("Series | Episode 7"), or, when it opens the
// title, to the last segment ("Episode 12 | Series"). Without any marker the last segment is the series
// ("Title | Series").
func (p *Parser) pipeLabel(parts []string) seriesLabel {
	last := len(parts) - 1
	for i := last; i >= 0; i-- {
		rest, episode, season := numberIn(parts[i])
		if rest == parts[i] {
			continue
		}
		if p.validName(trimName(rest)) {
			return seriesLabel{text: strings.TrimSpace(parts[i])}
		}
		var label seriesLabel
		end := i + 1
		if i > 0 && episode != nil && videoFormat.MatchString(normalizedName(rest)) {
			label.formatEpisode, label.formatSeason = episode, season
			end = i
		}
		// "Series | Season 2 | Episode 4": the marker is spread over the segments before it.
		for j := i - 1; j >= 0; j-- {
			label.text = strings.TrimSpace(strings.Join(parts[j:end], " "))
			if j == 0 && label.formatEpisode != nil {
				return label
			}
			if rest, _, _ := numberIn(label.text); p.validName(trimName(rest)) {
				return label
			}
		}
		break
	}
	return seriesLabel{text: strings.TrimSpace(parts[last])}
}

// stripNotes removes the bracketed tags that close a title ("[FR]", "[4K 60fps]") unless the tag is
// itself the episode marker ("[EP. 5]", "[5]").
func stripNotes(title string) string {
	for {
		note := trailingNote.FindString(title)
		if note == "" {
			return title
		}
		if rest, _, _ := readNumber(strings.TrimSpace(note)); rest != strings.TrimSpace(note) {
			return title
		}
		title = strings.TrimSpace(title[:len(title)-len(note)])
	}
}

// onlyTags reports whether a label is nothing but hashtags and !commands ("#shorts #fyp", "!don !sub").
func onlyTags(label string) bool {
	fields := strings.Fields(label)
	for _, field := range fields {
		if field[0] != '#' && field[0] != '!' {
			return false
		}
	}
	return len(fields) > 0
}

// splitPipes keeps compact title separators such as Title|Series, but not shell operators embedded in
// punctuation, such as :|:. Spaced and full-width pipes remain valid.
func splitPipes(title string) []string {
	var parts []string
	start := 0
	for i, r := range title {
		if r != '|' && r != '｜' {
			continue
		}
		before, _ := utf8.DecodeLastRuneInString(title[:i])
		after, _ := utf8.DecodeRuneInString(title[i+utf8.RuneLen(r):])
		if r == '|' && !unicode.IsSpace(before) && !unicode.IsSpace(after) &&
			!(unicode.IsLetter(before) || unicode.IsDigit(before)) {
			continue
		}
		if r == '|' && !unicode.IsSpace(before) && !unicode.IsSpace(after) &&
			!(unicode.IsLetter(after) || unicode.IsDigit(after)) {
			continue
		}
		parts = append(parts, title[start:i])
		start = i + utf8.RuneLen(r)
	}
	if len(parts) > 0 {
		parts = append(parts, title[start:])
	}
	return parts
}

// Number splits the explicit episode syntax off a title: what comes before it, the episode and the season.
// Only explicit syntax is numeric metadata; years, durations and bare trailing numbers are not. Wrapped
// numbers are restricted to three digits. Conflicting markers or a range ("#1-2") have no number.
// Callers use it to tell whether a title already carries its episode number, so reading it from the
// thumbnail would be pointless.
func (p *Parser) Number(title string) (rest string, episode *float64, season *int) {
	rest, episode, season = numberIn(title)
	if rest != title && strings.ContainsAny(title, "|｜-–—•") {
		if label, _ := p.label(title); label.formatEpisode != nil {
			_, episode, season = label.number()
		}
	}
	return rest, episode, season
}

func numberIn(title string) (rest string, episode *float64, season *int) {
	body := stripNotes(title)
	if rest, episode, season = readNumber(body); rest == body {
		return title, nil, nil
	}
	return rest, episode, season
}

func readNumber(title string) (rest string, episode *float64, season *int) {
	for _, pattern := range []*regexp.Regexp{seasonCompact, seasonWords} {
		if matches := pattern.FindAllStringSubmatchIndex(title, -1); len(matches) > 0 {
			match := matches[0]
			seasonNumber, _ := strconv.Atoi(title[match[2]:match[3]])
			episodeNumber, _ := strconv.ParseFloat(title[match[4]:match[5]], 64)
			if seasonNumber > 0 && episodeNumber > 0 {
				if len(matches) > 1 || numberRange.MatchString(title[match[1]:]) {
					return title[:match[0]], nil, nil
				}
				return title[:match[0]], &episodeNumber, &seasonNumber
			}
		}
	}
	var earliest []int
	count := 0
	primaryMatches := [][]int{}
	for _, pattern := range []*regexp.Regexp{episodeMarker, hashEpisode, wrappedEpisode} {
		for _, match := range pattern.FindAllStringSubmatchIndex(title, -1) {
			if markerPlausible(title, match) {
				primaryMatches = append(primaryMatches, match)
			}
		}
	}
	matches := [][]int{}
	partMatches := partMarker.FindAllStringSubmatchIndex(title, -1)
	for _, part := range partMatches {
		containsPrimary := false
		for _, primary := range primaryMatches {
			if primary[0] >= part[0] && primary[1] <= part[1] {
				containsPrimary = true
				break
			}
		}
		// "PART #1" is one marker; a later "Partie 2" after #34 is not.
		if containsPrimary || len(primaryMatches) == 0 {
			matches = append(matches, part)
		}
	}
	for _, primary := range primaryMatches {
		insidePart := false
		for _, part := range partMatches {
			if primary[0] >= part[0] && primary[1] <= part[1] {
				insidePart = true
				break
			}
		}
		if !insidePart {
			matches = append(matches, primary)
		}
	}
	for _, match := range matches {
		count++
		if earliest == nil || match[0] < earliest[0] {
			earliest = match
		}
	}
	if earliest != nil {
		episodeNumber, _ := strconv.ParseFloat(title[earliest[2]:earliest[3]], 64)
		if episodeNumber > 0 {
			if count > 1 || numberRange.MatchString(title[earliest[1]:]) {
				return title[:earliest[0]], nil, nil
			}
			return title[:earliest[0]], &episodeNumber, nil
		}
	}
	return title, nil, nil
}

// markerPlausible rejects the matches that are not episodes: a ranking ("#1 in the world") and the
// number after a language's hash sign ("C# 12").
func markerPlausible(title string, match []int) bool {
	if rankSuffix.MatchString(title[match[1]:]) {
		return false
	}
	if title[match[0]] == '#' && match[0] > 0 && match[0]+1 < len(title) {
		before, _ := utf8.DecodeLastRuneInString(title[:match[0]])
		after, _ := utf8.DecodeRuneInString(title[match[0]+1:])
		return !(unicode.IsLetter(before) && unicode.IsSpace(after))
	}
	return true
}

// trimName strips the delimiters, hashtag signs and emoji that surround a series name. A trailing '#'
// stays: it belongs to a name such as "C#".
func trimName(name string) string {
	name = strings.TrimLeftFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("|｜-–—:;#([•/", r) || decoration(r)
	})
	return strings.TrimRightFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("|｜-–—:;([•/", r) || decoration(r)
	})
}

// decoration reports the symbols and emoji creators put around titles: they never belong to a name.
// Only emoji pieces are listed, not every combining mark, so accents of a name survive.
func decoration(r rune) bool {
	return unicode.In(r, unicode.So, unicode.Sk) || r == '\uFE0F' || r == '\u200D' || r == '\u20E3'
}

// normalizedName folds a series name to the letters and digits that identify it: case, punctuation,
// apostrophes and spacing do not tell two spellings apart.
func normalizedName(name string) string {
	var normalized strings.Builder
	space := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && normalized.Len() > 0 {
				normalized.WriteByte(' ')
			}
			normalized.WriteRune(r)
			space = false
		} else if r != '\'' && r != '’' && r != '‘' {
			space = true
		}
	}
	return normalized.String()
}

func (p *Parser) validName(name string) bool {
	normalized := normalizedName(name)
	if len([]rune(normalized)) < 3 {
		return false
	}
	letter := false
	for _, r := range normalized {
		if unicode.IsLetter(r) {
			letter = true
			break
		}
	}
	if !letter {
		return false
	}
	if p.reserved[normalized] || topList.MatchString(normalized) || videoFormat.MatchString(normalized) {
		return false
	}
	switch normalized {
	case "episode", "épisode", "episodes", "épisodes", "ep", "live", "stream", "vod", "gaming", "fr", "vf", "vostfr", "français", "english", "part", "partie", "highlights", "best of", "subscribe", "abonnez vous", "shorts", "short", "clips", "clip", "trailer", "bande annonce", "4k", "hd", "60fps":
		return false
	}
	return true
}
