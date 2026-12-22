package main

import (
	"regexp"
	"sort"
	"strings"
)

// Task titles stay on this computer (ADR-0010), so a model asked to "find a
// time for paperwork" sees seven tasks and no names, and picks by length. The
// owner's own words say which one they mean. They are compared with the titles
// here, and only the answer goes along: that this task shares words with the
// message the model is reading anyway.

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
}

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

// markMentionedTasks marks the tasks whose titles the message comes closest
// to, and puts them first. Half of a title's telling words is a mention. Less
// is one only when no other title has the words that matched, so "the slides"
// finds "Prepare slides for the quarterly review" and "the call" does not
// choose between two calls.
func markMentionedTasks(message string, titles map[string]string, tasks []assistantTaskContext) {
	said := tellingWords(message)
	if len(said) == 0 {
		return
	}
	holders := map[string]int{}
	matched := make([][]string, len(tasks))
	share := make([]float64, len(tasks))
	best := 0.0
	for i, task := range tasks {
		words := tellingWords(titles[task.TaskID])
		for word := range words {
			if said[word] {
				matched[i] = append(matched[i], word)
				holders[word]++
			}
		}
		if len(words) > 0 {
			share[i] = float64(len(matched[i])) / float64(len(words))
		}
		best = max(best, share[i])
	}
	if best == 0 {
		return
	}
	for i := range tasks {
		if share[i] < best {
			continue
		}
		own := best >= 0.5
		for _, word := range matched[i] {
			own = own || holders[word] == 1
		}
		tasks[i].Mentioned = own
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].Mentioned && !tasks[j].Mentioned })
}
