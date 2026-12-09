package series

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/KevinBonnoron/viyu/apps/server/internal/platform"
)

// joinNames merges, within a channel, a series into the one whose name only adds words to its own
// ("Let's play FUTURE REDEEMED" into "Let's play XENOBLADE CHRONICLES 3 - FUTURE REDEEMED"), when the two
// numberings together form one run. A series that more than one longer name could take stays alone.
func joinNames(groups map[string]*Series, openers map[string][]Item, episodes map[string]int) {
	words := make(map[*Series][]string, len(groups))
	byChannel := map[string][]*Series{}
	for _, group := range groups {
		words[group] = strings.Fields(normalizedName(group.Title))
		key := group.Platform + "\x00" + group.ChannelID
		byChannel[key] = append(byChannel[key], group)
	}
	for _, list := range byChannel {
		sort.Slice(list, func(i, j int) bool {
			if len(words[list[i]]) != len(words[list[j]]) {
				return len(words[list[i]]) < len(words[list[j]])
			}
			return list[i].ID < list[j].ID
		})
		for _, short := range list {
			if groups[short.ID] != short {
				continue
			}
			var target *Series
			ambiguous := false
			for _, long := range list {
				if long == short || groups[long.ID] != long || !joinable(short, long, words, episodes) {
					continue
				}
				if target != nil {
					ambiguous = true
					break
				}
				target = long
			}
			if target == nil || ambiguous {
				continue
			}
			target.Items = append(target.Items, short.Items...)
			openers[target.ID] = append(openers[target.ID], openers[short.ID]...)
			delete(openers, short.ID)
			delete(groups, short.ID)
		}
	}
}

// CouldJoinName applies the name relation of joinNames before OCR reveals whether the numbering can join.
func CouldJoinName(name string, numbered []string) bool {
	words := strings.Fields(normalizedName(name))
	for _, other := range numbered {
		otherWords := strings.Fields(normalizedName(other))
		if len(words) == len(otherWords) {
			continue
		}
		if subsequence(words, otherWords) || subsequence(otherWords, words) {
			return true
		}
	}
	return false
}

func joinable(short, long *Series, words map[*Series][]string, episodes map[string]int) bool {
	if len(words[short]) >= len(words[long]) || !subsequence(words[short], words[long]) {
		return false
	}
	items := append(append([]Item(nil), short.Items...), long.Items...)
	numbers := make([]float64, len(items))
	for i, item := range items {
		number, ok := numberOf(item, episodes)
		if !ok {
			return false
		}
		numbers[i] = number
	}
	sorted := append([]float64(nil), numbers...)
	sort.Float64s(sorted)
	for i := 1; i < len(sorted); i++ {
		if math.Abs(sorted[i]-sorted[i-1]-1) > 1e-9 {
			return false
		}
	}
	return publicationFollowsEpisodes(items, numbers)
}

// numberOf is the episode a video of a seasonless series carries, from its title or else its thumbnail.
func numberOf(item Item, episodes map[string]int) (float64, bool) {
	if item.Season != nil {
		return 0, false
	}
	if item.Episode != nil {
		return *item.Episode, true
	}
	if number := episodes[episodeKey(item.Video)]; number > 0 {
		return float64(number), true
	}
	return 0, false
}

func publicationFollowsEpisodes(items []Item, numbers []float64) bool {
	dated := make([]int, 0, len(items))
	for i, item := range items {
		if !publication(item.Video.Published).IsZero() {
			dated = append(dated, i)
		}
	}
	sort.Slice(dated, func(a, b int) bool { return numbers[dated[a]] < numbers[dated[b]] })
	for i := range dated {
		for j := i + 1; j < len(dated); j++ {
			if publishedBefore(items[dated[j]].Video.Published, items[dated[i]].Video.Published) {
				return false
			}
		}
	}
	return true
}

// publishedBefore compares by day as soon as one of the two publications is known only to the day.
func publishedBefore(a, b string) bool {
	ta, tb := publication(a), publication(b)
	if !platform.HasTime(a) || !platform.HasTime(b) {
		ta, tb = ta.Truncate(24*time.Hour), tb.Truncate(24*time.Hour)
	}
	return ta.Before(tb)
}

func subsequence(short, long []string) bool {
	i := 0
	for _, word := range long {
		if i < len(short) && short[i] == word {
			i++
		}
	}
	return i == len(short)
}
