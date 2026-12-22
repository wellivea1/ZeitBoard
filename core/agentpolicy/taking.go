package agentpolicy

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// "Take" is overwhelmingly ordinary English: people take trains, calls, days
// off and children to school. It is also how a question about a medicine is
// put, and a medicine's name can be any word at all, so no list of substances
// is enough. What is being taken is therefore read, and only what is plainly
// not a medicine is let through: "my Xyzzyzine", "it" and "two before bed"
// are refused, whatever they turn out to be.

// asksAboutTakingSomething reports a question or a request about whether, when
// or how much of something to take, where the something may be a medicine.
func asksAboutTakingSomething(message, text string) bool {
	if !hasAny(text,
		"how much", "how many", "what dose", "which dose", "how often",
		"should i", "should we", "when should", "what time should", "when do i", "when to take",
		"is it safe", "safe to", "is it ok", "is it okay", "ok to", "okay to", "can i", "could i", "may i",
		"time to take", "times to take", "best time", "remind me",
	) {
		return false
	}
	// "How much time will the paperwork take?": the time is what is taken.
	time := hasAny(text, "how much time", "how much longer", "how long")
	for _, object := range takenAfter(message) {
		// What is taken can also come first: "Which train should I take?"
		if len(object) == 0 || oneOf(strings.ToLower(object[0]), phraseEnds) {
			if asked := askedWhich.FindStringSubmatch(text); time || (asked != nil && isEveryday(asked[1])) {
				continue
			}
		}
		if !isOrdinaryToTake(object, wordsBefore(message, object)) {
			return true
		}
	}
	return false
}

// takenAfter gives what follows each "take" or "taking": the words up to the
// end of the clause, as they were written. With verbs, only a "taking" that
// follows one of them counts ("stop taking").
func takenAfter(message string, verbs ...string) [][]string {
	var objects [][]string
	for _, clause := range strings.FieldsFunc(message, func(r rune) bool { return strings.ContainsRune(".,;:?!\n()\"", r) }) {
		words := wordPattern.FindAllString(strings.ReplaceAll(clause, "’", "'"), -1)
		for i, word := range words {
			lower := strings.ToLower(word)
			if lower != "take" && lower != "taking" {
				continue
			}
			if len(verbs) > 0 && (lower != "taking" || i == 0 || !oneOf(strings.ToLower(words[i-1]), verbs)) {
				continue
			}
			objects = append(objects, words[i+1:min(len(words), i+9)])
		}
	}
	return objects
}

// wordsBefore are the message's words up to the object, which say what an "it"
// may stand for.
func wordsBefore(message string, object []string) []string {
	words := wordPattern.FindAllString(strings.ReplaceAll(message, "’", "'"), -1)
	for i := range words {
		if len(object) > 0 && i+len(object) <= len(words) && strings.Join(words[i:i+len(object)], " ") == strings.Join(object, " ") {
			return words[:i]
		}
	}
	return words
}

// isOrdinaryToTake reports whether what is taken is plainly not a medicine.
// before is what came earlier in the message, for an "it" to stand for.
func isOrdinaryToTake(object, before []string) bool {
	if len(object) == 0 {
		return false // "How much should I take?"
	}
	words := make([]string, len(object))
	for i, word := range object {
		words[i] = strings.ToLower(word)
	}
	if isAnAmountUpTo(words) {
		return false
	}
	if isASetPhrase(words) {
		return true
	}
	if along, said := goesAlong(words); said {
		return along
	}
	return isAnOrdinaryThing(object, words[0], before)
}

// isAnAmountUpTo is "up to three", which only looks like "take up".
func isAnAmountUpTo(words []string) bool {
	return len(words) > 2 && words[0] == "up" && words[1] == "to" && isNumber(words[2])
}

// isASetPhrase is "take over", "take part", "take Tuesday", "take tomorrow
// off", "take the turkey out", "take it easy".
func isASetPhrase(words []string) bool {
	if oneOf(words[0], phrasal) || oneOf(words[0], weekdays) {
		return true
	}
	if len(words) > 1 && words[0] == "it" && oneOf(words[1], []string{"easy", "slow", "slowly"}) {
		return true
	}
	return oneOf("off", words[1:]) || oneOf("out", words[1:])
}

// goesAlong reads where something is taken: "my kids to school", "the dog for a
// walk", "it home". A medicine is taken to do something, as in "take it to fall
// asleep". said is false when neither is there to read.
func goesAlong(words []string) (along, said bool) {
	for i, word := range words {
		next, following := "", ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		if i+2 < len(words) {
			following = words[i+2]
		}
		if (word == "to" || word == "into") && next != "" {
			return !oneOf(next, effects), true
		}
		if i == 0 {
			continue
		}
		homeward := oneOf(word, homewards) && words[i-1] != "at"
		outing := word == "for" && (next == "a" || next == "an") && oneOf(following, outings)
		withSomeone := word == "with" && oneOf(next, []string{"me", "us", "them", "him", "her"})
		if homeward || outing || withSomeone {
			return true, true
		}
	}
	return false, false
}

// isAnOrdinaryThing judges the thing itself, by its name and by the word before
// it: "the scenic route", "a pottery class", "my Xyzzyzine", "another one".
func isAnOrdinaryThing(object []string, first string, before []string) bool {
	determiner, thing := thingTaken(object, first)
	name := strings.ToLower(thing)
	switch {
	case thing == "":
		// "take the 2 PM", but not "take two before bed".
		return determiner == "the" && len(object) > 1 && isNumber(object[1])
	case isEveryday(name):
		return true
	case oneOf(name, pronouns) && name == first:
		// "There is a class at six. Should I take it?"
		for _, word := range before {
			if isEveryday(strings.ToLower(word)) {
				return true
			}
		}
		return false
	case oneOf(name, amounts):
		return false // "take the other half", "take another one"
	case determiner == "the":
		return true
	default:
		return oneOf(determiner, []string{"a", "an", "some", "any"}) && !startsUpper(thing) && !soundsLikeAMedicine(name)
	}
}

// thingTaken is the last word of what is named before a time or a reason, and
// the determiner in front of it: "my" and "break" in "my lunch break at noon".
func thingTaken(object []string, first string) (determiner, thing string) {
	rest := object
	if oneOf(first, determiners) || isNumber(first) {
		determiner, rest = first, object[1:]
	}
	for len(rest) > 0 && (isNumber(rest[0]) || oneOf(strings.ToLower(rest[0]), leading)) {
		rest = rest[1:]
	}
	for i, word := range rest {
		lower := strings.ToLower(word)
		if oneOf(lower, phraseEnds) || isNumber(word) || (i > 0 && oneOf(lower, determiners)) {
			break
		}
		thing = word
	}
	if thing == "" && oneOf(determiner, pronouns) {
		thing = first // "take this before bed"
	}
	return determiner, thing
}

// soundsLikeAMedicine knows the endings medicines are named with, for a name
// written without its capital.
func soundsLikeAMedicine(name string) bool {
	for _, ending := range []string{
		"zine", "zepam", "zolam", "pidem", "clone", "xant", "xetine", "pram", "traline", "tonin", "teon", "finil",
		"barbital", "profen", "cillin", "mycin", "statin", "olol", "pril", "sartan", "prazole", "zepine", "tapine",
		"triptan", "phenidate", "amphetamine", "azepam",
	} {
		if len(name) > len(ending)+1 && strings.HasSuffix(name, ending) && name != "magazine" && name != "cyclone" {
			return true
		}
	}
	return false
}

func isEveryday(name string) bool {
	return oneOf(name, everyday) || oneOf(strings.TrimSuffix(name, "s"), everyday)
}

func oneOf(word string, words []string) bool {
	for _, candidate := range words {
		if word == candidate {
			return true
		}
	}
	return false
}

func isNumber(word string) bool {
	return unicode.IsDigit([]rune(word)[0]) || oneOf(strings.ToLower(word), []string{
		"two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
	})
}

func startsUpper(word string) bool {
	first, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(first)
}

var askedWhich = regexp.MustCompile(` (?:how many|which|what) (?:[a-z0-9']+ ){0,2}?([a-z']+) (?:can|could|should|do|would|must) (?:i|we) (?:have to |need to )?take `)

var (
	weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "today", "tomorrow"}
	phrasal  = []string{
		"off", "out", "over", "on", "in", "part", "place", "care", "turns", "note", "notes", "stock", "charge", "up", "down",
		"back", "away", "advantage", "action", "apart", "after", "inventory", "attendance", "time",
	}
	determiners = []string{
		"the", "a", "an", "some", "any", "another", "each", "every", "my", "our", "his", "her", "their", "your",
		"this", "that", "these", "those",
	}
	homewards = []string{"home", "along", "outside", "inside", "abroad", "upstairs", "downstairs"}
	pronouns  = []string{"it", "that", "this", "them", "these", "those", "one"}
	// Words between a determiner and the thing: "the later train", "the 2 PM slot".
	leading = []string{"am", "pm", "next", "first", "last", "later", "earlier", "early", "late", "right"}
	// What someone or something is taken along "for a".
	outings = []string{
		"walk", "drive", "ride", "run", "swim", "stroll", "hike", "spin", "coffee", "service", "repair", "checkup",
		"wash", "haircut", "visit", "tour", "trip",
	}
	// What a medicine is taken "to" do.
	effects = []string{
		"sleep", "fall", "help", "stay", "get", "feel", "calm", "relax", "stop", "make", "keep", "shift", "reset",
		"adjust", "fix", "wake", "reduce", "treat", "avoid", "prevent", "be", "advance", "delay",
	}
	// Where the name of the thing taken ends.
	phraseEnds = []string{
		"before", "after", "at", "on", "in", "with", "without", "for", "to", "from", "of", "when", "if", "while",
		"during", "until", "till", "by", "and", "or", "then", "now", "today", "tonight", "tomorrow", "again",
		"earlier", "later", "early", "late", "instead", "each", "every", "once", "twice", "daily", "nightly",
		"first", "too", "so", "as", "because", "since", "next", "this", "that", "right", "please", "anymore",
		"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "am", "pm",
	}
	// Words for how much of something, which name no thing.
	amounts = []string{
		"one", "ones", "half", "couple", "few", "second", "first", "third", "last", "extra", "little", "bit",
		"smaller", "bigger", "higher", "lower", "double", "full", "whole", "rest", "other", "others", "same",
		"usual", "normal", "maximum", "max", "minimum", "more", "less", "amount", "lot", "thing", "something",
		"anything", "stuff",
	}
	everyday = []string{
		// getting about
		"train", "bus", "tram", "metro", "subway", "tube", "underground", "taxi", "cab", "uber", "lyft", "car",
		"bike", "bicycle", "scooter", "ferry", "boat", "plane", "flight", "shuttle", "stairs", "elevator", "lift",
		"escalator", "highway", "motorway", "freeway", "road", "route", "street", "bridge", "tunnel", "exit", "trip",
		"ride", "drive", "detour", "turn", "tour", "amtrak", "eurostar",
		// things done
		"break", "lunch", "dinner", "breakfast", "brunch", "nap", "siesta", "walk", "stroll", "hike", "run", "jog",
		"swim", "shower", "bath", "call", "meeting", "appointment", "class", "classes", "lesson", "course", "exam",
		"test", "quiz", "interview", "shift", "slot", "session", "vacation", "holiday", "pto", "leave", "day",
		"week", "weekend", "month", "hour", "minute", "moment", "photo", "picture", "selfie", "video", "message",
		"order", "delivery", "survey", "vote", "seat", "step", "look", "risk", "chance", "job", "lead", "project",
		"task", "laundry", "trash", "rubbish", "garbage", "recycling", "bin", "temperature", "pressure", "pulse",
		"measurement", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "tomorrow",
		"way", "path", "line", "service", "offer", "place", "option", "route",
		// who and what goes along
		"dog", "puppy", "cat", "pet", "kid", "child", "children", "baby", "son", "daughter", "mom", "mum", "mother",
		"dad", "father", "parent", "family", "wife", "husband", "partner", "spouse", "brother", "sister", "grandma",
		"grandpa", "grandmother", "grandfather", "nephew", "niece", "friend", "guest", "laptop", "computer", "phone",
		"camera", "package", "parcel", "letter", "book", "box", "boxes", "clothes", "coat", "suit", "key",
		"donation", "bag", "suitcase", "backpack", "umbrella", "passport", "wallet", "ticket", "charger",
		"headphones", "glasses", "shoes", "jacket", "towel", "notebook", "guitar", "violin", "instrument", "gift",
		"present", "card", "cake", "food", "snack", "document", "paper", "paperwork", "form", "file", "homework",
		"license", "licence", "nan", "gran", "grandson", "granddaughter", "nurse", "neighbour", "neighbor",
	}
)
