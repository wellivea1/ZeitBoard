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

// markMentionedTasks marks the tasks the message names, and puts them first. A
// task is named when no other title holds more of the words said, and enough of
// its own were: a third, or as many as in the closest title. So "the slides"
// finds "Prepare slides for the quarterly review", "paperwork and the tap"
// finds both, and "my call" finds every call, however long its title, so that
// the assistant asks which.
func markMentionedTasks(message string, titles map[string]string, tasks []assistantTaskContext) {
	said := tellingWords(message)
	if len(said) == 0 {
		return
	}
	matched := make([]map[string]bool, len(tasks))
	share := make([]float64, len(tasks))
	best := 0.0
	for i, task := range tasks {
		words := tellingWords(titles[task.TaskID])
		matched[i] = map[string]bool{}
		for word := range words {
			if said[word] {
				matched[i][word] = true
			}
		}
		if len(words) > 0 {
			share[i] = float64(len(matched[i])) / float64(len(words))
		}
		best = max(best, share[i])
	}
	for i := range tasks {
		if len(matched[i]) == 0 {
			continue
		}
		enough, outdone := share[i] >= 1.0/3, false
		for j := range tasks {
			enough = enough || share[j] == best && holdsAll(matched[i], matched[j])
			outdone = outdone || len(matched[j]) > len(matched[i]) && holdsAll(matched[j], matched[i])
		}
		tasks[i].Mentioned = enough && !outdone
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].Mentioned && !tasks[j].Mentioned })
}

func holdsAll(words, wanted map[string]bool) bool {
	for word := range wanted {
		if !words[word] {
			return false
		}
	}
	return true
}
