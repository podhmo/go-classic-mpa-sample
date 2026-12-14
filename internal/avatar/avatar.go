// Package avatar defines the stable animal identities assigned to users.
// The database stores only the catalog key; emoji and display tones remain
// application constants so old rows keep the same rendering.
package avatar

import "math/rand/v2"

// Entry is one assignable animal identity.
type Entry struct {
	key   string
	Emoji string
	Tone  string
}

var catalog = [...]Entry{
	{key: "fox", Emoji: "🦊", Tone: "orange"},
	{key: "penguin", Emoji: "🐧", Tone: "sky"},
	{key: "frog", Emoji: "🐸", Tone: "green"},
	{key: "octopus", Emoji: "🐙", Tone: "rose"},
	{key: "bee", Emoji: "🐝", Tone: "gold"},
	{key: "whale", Emoji: "🐳", Tone: "blue"},
	{key: "owl", Emoji: "🦉", Tone: "sand"},
	{key: "unicorn", Emoji: "🦄", Tone: "purple"},
	{key: "panda", Emoji: "🐼", Tone: "silver"},
	{key: "turtle", Emoji: "🐢", Tone: "teal"},
	{key: "cat", Emoji: "🐱", Tone: "gold"},
	{key: "butterfly", Emoji: "🦋", Tone: "sky"},
	{key: "dog", Emoji: "🐶", Tone: "orange"},
	{key: "wolf", Emoji: "🐺", Tone: "silver"},
	{key: "lion", Emoji: "🦁", Tone: "sand"},
	{key: "tiger", Emoji: "🐯", Tone: "orange"},
	{key: "horse", Emoji: "🐴", Tone: "sand"},
	{key: "monkey", Emoji: "🐵", Tone: "teal"},
	{key: "rabbit", Emoji: "🐰", Tone: "rose"},
	{key: "bear", Emoji: "🐻", Tone: "sand"},
	{key: "koala", Emoji: "🐨", Tone: "silver"},
	{key: "elephant", Emoji: "🐘", Tone: "blue"},
	{key: "dolphin", Emoji: "🐬", Tone: "sky"},
	{key: "snake", Emoji: "🐍", Tone: "green"},
	{key: "mouse", Emoji: "🐭", Tone: "silver"},
	{key: "hamster", Emoji: "🐹", Tone: "gold"},
	{key: "cow", Emoji: "🐮", Tone: "purple"},
	{key: "pig", Emoji: "🐷", Tone: "rose"},
	{key: "zebra", Emoji: "🦓", Tone: "blue"},
	{key: "deer", Emoji: "🦌", Tone: "purple"},
	{key: "giraffe", Emoji: "🦒", Tone: "gold"},
	{key: "camel", Emoji: "🐪", Tone: "purple"},
	{key: "llama", Emoji: "🦙", Tone: "teal"},
	{key: "sheep", Emoji: "🐑", Tone: "blue"},
	{key: "goat", Emoji: "🐐", Tone: "teal"},
	{key: "rooster", Emoji: "🐓", Tone: "orange"},
	{key: "duck", Emoji: "🦆", Tone: "sky"},
	{key: "eagle", Emoji: "🦅", Tone: "orange"},
	{key: "bat", Emoji: "🦇", Tone: "purple"},
	{key: "crocodile", Emoji: "🐊", Tone: "green"},
	{key: "lizard", Emoji: "🦎", Tone: "green"},
	{key: "hedgehog", Emoji: "🦔", Tone: "sand"},
	{key: "kangaroo", Emoji: "🦘", Tone: "rose"},
	{key: "otter", Emoji: "🦦", Tone: "gold"},
	{key: "seal", Emoji: "🦭", Tone: "sky"},
	{key: "shark", Emoji: "🦈", Tone: "blue"},
	{key: "crab", Emoji: "🦀", Tone: "rose"},
	{key: "squid", Emoji: "🦑", Tone: "green"},
}

// Lookup returns the catalog entry for key. Unknown and empty keys have no
// avatar; callers render the plain author name for both.
func Lookup(key string) (Entry, bool) {
	for _, e := range catalog {
		if e.key == key {
			return e, true
		}
	}
	return Entry{}, false
}

// Choose picks randomly among the least-used catalog keys. Missing keys in
// counts mean zero uses, so unused animals win before any key can repeat.
func Choose(counts map[string]int) string {
	var ties [len(catalog)]string
	min, n := counts[catalog[0].key], 0
	for _, e := range catalog {
		c := counts[e.key]
		if c < min {
			min, n = c, 0
		}
		if c == min {
			ties[n] = e.key
			n++
		}
	}
	return ties[rand.IntN(n)]
}

// Count returns how many catalog entries exist. Tests use it to size the
// uniqueness window without duplicating the catalog.
func Count() int { return len(catalog) }
