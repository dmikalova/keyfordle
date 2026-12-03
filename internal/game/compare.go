// Package game holds KeyFordle's rules: how a guess compares to the day's
// card, how a game replays from its guesses, and the player's own results.
//
// The rules are upstream KFStats' compareCards and the page's game state,
// moved from the browser to the server so that the page never holds the
// day's card before the game ends.
package game

import (
	"strings"

	"github.com/dmikalova/keyforge-wordle/internal/cards"
)

// MaxGuesses is the number of guesses a player has before the game counts as
// lost.
const MaxGuesses = 6

// The results of one comparison. The JSON values are upstream's, because the
// browser keeps them in saved games.
const (
	Exact    = "exact"
	None     = "none"
	Higher   = "higher"
	Lower    = "lower"
	MoreRare = "more_rare"
	LessRare = "less_rare"
	Earlier  = "earlier"
	Later    = "later"

	Correct = "correct"
	Present = "present"
	Absent  = "absent"
)

// Guess is one guess and how it compares to the day's card. Its JSON is
// upstream's GuessResult, which the browser keeps in saved games.
type Guess struct {
	Card           cards.Card `json:"card"`
	NameMatches    []string   `json:"nameMatches"`
	HouseMatch     string     `json:"houseMatch"`
	TypeMatch      string     `json:"typeMatch"`
	RarityMatch    string     `json:"rarityMatch"`
	AmberMatch     string     `json:"amberMatch"`
	PowerMatch     string     `json:"powerMatch"`
	ArmorMatch     string     `json:"armorMatch"`
	ExpansionMatch string     `json:"expansionMatch"`
}

// rarityOrder ranks the rarities, least rare first. A rarity not in the list
// matches nothing but itself.
var rarityOrder = map[string]int{
	"Common":    1,
	"Uncommon":  2,
	"Rare":      3,
	"Special":   4,
	"Variant":   5,
	"Evil Twin": 5,
}

// Compare returns how guessed compares to target.
func Compare(guessed, target cards.Card) Guess {
	return Guess{
		Card:           guessed,
		NameMatches:    compareNames(guessed.Name, target.Name),
		HouseMatch:     same(guessed.House, target.House),
		TypeMatch:      same(guessed.CardType, target.CardType),
		RarityMatch:    compareRarity(guessed.Rarity, target.Rarity),
		AmberMatch:     compareInts(guessed.Amber, target.Amber),
		PowerMatch:     compareStats(guessed.Power, target.Power),
		ArmorMatch:     compareStats(guessed.Armor, target.Armor),
		ExpansionMatch: compareExpansion(guessed.Expansion, target.Expansion),
	}
}

func same(a, b string) string {
	if a == b {
		return Exact
	}

	return None
}

// compareNames colors each letter of the guessed name the Wordle way: correct
// in the right spot, present elsewhere in the target, absent otherwise. A
// letter counts only as often as the target has it. Case does not matter.
func compareNames(guessed, target string) []string {
	g := []rune(strings.ToLower(guessed))
	t := []rune(strings.ToLower(target))
	out := make([]string, len(g))
	left := map[rune]int{}

	for _, r := range t {
		left[r]++
	}

	for i, r := range g {
		out[i] = Absent

		if i < len(t) && r == t[i] {
			out[i] = Correct
			left[r]--
		}
	}

	for i, r := range g {
		if out[i] == Correct {
			continue
		}

		if left[r] > 0 {
			out[i] = Present
			left[r]--
		}
	}

	return out
}

func compareRarity(guessed, target string) string {
	if guessed == "" || target == "" {
		return None
	}

	if guessed == target {
		return Exact
	}

	g, t := rarityOrder[guessed], rarityOrder[target]

	switch {
	case g == 0 || t == 0:
		return None
	case g > t:
		return MoreRare
	case g < t:
		return LessRare
	default:
		return None
	}
}

func compareInts(guessed, target int) string {
	switch {
	case guessed > target:
		return Higher
	case guessed < target:
		return Lower
	default:
		return Exact
	}
}

// stat is a power or armor value: a number, X, or nothing.
type stat struct {
	n    int
	x    bool
	none bool
}

// parseStat reads a power or armor value as upstream did: empty and "-" are
// nothing, "X" is X, and otherwise the leading integer counts.
func parseStat(v *string) stat {
	if v == nil || *v == "" || *v == "-" {
		return stat{none: true}
	}

	if strings.EqualFold(*v, "x") {
		return stat{x: true}
	}

	n, ok := leadingInt(*v)
	if !ok {
		return stat{none: true}
	}

	return stat{n: n}
}

// leadingInt reads the integer at the start of s, after any spaces, like
// JavaScript's parseInt.
func leadingInt(s string) (int, bool) {
	s = strings.TrimLeft(s, " \t\n")
	sign := 1

	if s != "" && (s[0] == '-' || s[0] == '+') {
		if s[0] == '-' {
			sign = -1
		}

		s = s[1:]
	}

	n, digits := 0, 0
	for digits < len(s) && s[digits] >= '0' && s[digits] <= '9' {
		n = n*10 + int(s[digits]-'0')
		digits++
	}

	return sign * n, digits > 0
}

// compareStats compares two power or armor values. Two empty values match,
// and so do two X values. A number and X or nothing never match.
func compareStats(guessed, target *string) string {
	g, t := parseStat(guessed), parseStat(target)

	switch {
	case g.none && t.none, g.x && t.x:
		return Exact
	case g.none || t.none || g.x || t.x:
		return None
	default:
		return compareInts(g.n, t.n)
	}
}

// compareExpansion compares Master Vault set IDs: a lower ID is an earlier
// set.
func compareExpansion(guessed, target int) string {
	switch {
	case guessed == 0 || target == 0:
		return None
	case guessed < target:
		return Earlier
	case guessed > target:
		return Later
	default:
		return Exact
	}
}

// Expansions names the sets by Master Vault ID, as the page shows them.
var Expansions = map[int]string{
	341: "CotA",
	435: "AoA",
	452: "WC",
	907: "D",
	479: "MM",
	496: "DT",
	600: "WoE",
	601: "UC22",
	609: "VM23",
	700: "GR",
	722: "M",
	737: "VM24",
	800: "AS",
	855: "ToC",
	874: "MMM",
	939: "VM25",
	886: "PV",
	918: "CC",
	// Sets upstream's map lacked. Their cards are in the keyforge.cards pool.
	892: "MCW",
	928: "DM",
	964: "VM26",
}
