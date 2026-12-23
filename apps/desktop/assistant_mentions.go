package main

import (
	"regexp"
	"sort"
	"strings"
)

// The names of tasks, events and people stay on this computer (ADR-0010), so a
// model asked to "find a time for paperwork" sees seven tasks and no names, and
// picks by length. The owner's own words say which one they mean. They are
// compared with the names here, and only the answer goes along: that this one
// shares words with the message the model is reading anyway.

var titleWord = regexp.MustCompile(`[\pL\pN]+`)

// Words that say what to do with a task or when, not which task it is.
var plainWords = map[string]bool{}

func init() {
	for _, word := range strings.Fields(`a an the my our your some any this that these those it i me we you to for of on in
		at by and or with about from into up out off is are be do does did can could should would will have has need want
		find fit move plan put place schedule reschedule make get time slot window hour minute day week today tonight
		tomorrow morning afternoon evening night before after between next later earlier soon when where what which how
		long much many please help task thing monday tuesday wednesday thursday friday saturday sunday am pm free
		one two three four five six seven eight nine ten`) {
		plainWords[word] = true
	}
	for _, word := range strings.Fields(`call ring phone email message text write speak talk meet see visit buy get pick
		book pay order send check`) {
		deedWords[word] = true
	}
}

// deedWords say what is done as much as with whom. "Call Mum" names Mum and not
// every call there is to make, but "my call" can only mean one of those.
var deedWords = map[string]bool{}

// tellingWords are the words of a text that can name a task, each in one form:
// "Groceries" and "grocery" are the same word.
func tellingWords(text string) map[string]bool {
	words := map[string]bool{}
	for _, word := range titleWord.FindAllString(strings.ToLower(text), -1) {
		word = singular(word)
		if len([]rune(word)) > 1 && !plainWords[word] && strings.Trim(word, "0123456789") != "" {
			words[word] = true
		}
	}
	return words
}

func singular(word string) string {
	switch {
	case strings.HasSuffix(word, "ies") && len(word) > 4:
		return strings.TrimSuffix(word, "ies") + "y"
	case strings.HasSuffix(word, "ss"), strings.HasSuffix(word, "us"), len(word) < 4:
		return word
	default:
		return strings.TrimSuffix(word, "s")
	}
}

// namedIn says which names a message means. One is meant when no other holds
// more of the words said, and enough of its own were: a third, or as many as in
// the closest. So "the slides" finds "Prepare slides for the quarterly review",
// "paperwork and the tap" finds both, and "my call" finds every call, however
// long its name, so that the assistant asks which.
func namedIn(message string, names []string) []bool {
	named := make([]bool, len(names))
	said := tellingWords(message)
	matched := make([]map[string]bool, len(names))
	share := make([]float64, len(names))
	telling := false
	for i, name := range names {
		words := tellingWords(name)
		matched[i] = map[string]bool{}
		for word := range words {
			if said[word] {
				matched[i][word] = true
				telling = telling || !deedWords[word]
			}
		}
		if len(words) > 0 {
			share[i] = float64(len(matched[i])) / float64(len(words))
		}
	}
	best := 0.0
	for i := range names {
		if telling && onlyDeeds(matched[i]) {
			matched[i], share[i] = nil, 0
		}
		best = max(best, share[i])
	}
	for i := range names {
		if len(matched[i]) == 0 {
			continue
		}
		enough, outdone := share[i] >= 1.0/3, false
		for j := range names {
			enough = enough || share[j] == best && holdsAll(matched[i], matched[j])
			outdone = outdone || len(matched[j]) > len(matched[i]) && holdsAll(matched[j], matched[i])
		}
		named[i] = enough && !outdone
	}
	return named
}

func onlyDeeds(words map[string]bool) bool {
	for word := range words {
		if !deedWords[word] {
			return false
		}
	}
	return true
}

func holdsAll(words, wanted map[string]bool) bool {
	for word := range wanted {
		if !words[word] {
			return false
		}
	}
	return true
}

// markMentioned marks the tasks, events and people the message names, and puts
// the named tasks first. All are compared together, so "my call with Priya" is
// the event of that name and not a call that waits in Plan.
func markMentioned(message string, taskTitles map[string]string, people []ReachingContactDTO, refs map[string]string, payload *assistantContextPayload) {
	names := make([]string, 0, len(payload.Tasks)+len(payload.FixedEvents)+len(people))
	for _, task := range payload.Tasks {
		names = append(names, taskTitles[task.TaskID])
	}
	for _, event := range payload.FixedEvents {
		names = append(names, event.title)
	}
	for _, person := range people {
		names = append(names, person.Label)
	}
	named := namedIn(message, names)
	for i := range payload.Tasks {
		payload.Tasks[i].Mentioned = named[i]
	}
	named = named[len(payload.Tasks):]
	for i := range payload.FixedEvents {
		payload.FixedEvents[i].Mentioned = named[i]
	}
	named = named[len(payload.FixedEvents):]
	payload.MentionedPeople = nil
	for i, person := range people {
		if named[i] {
			payload.MentionedPeople = append(payload.MentionedPeople, refs[person.ID])
		}
	}
	sort.SliceStable(payload.Tasks, func(i, j int) bool { return payload.Tasks[i].Mentioned && !payload.Tasks[j].Mentioned })
}
