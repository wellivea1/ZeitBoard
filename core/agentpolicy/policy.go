// Package agentpolicy decides which questions an assistant may answer. ZeitBoard
// gives no medical advice, so a question that asks for a medical decision is
// refused in one fixed sentence, before any model reads it, and a model's
// answer is read again on the way out.
//
// The words of such a question are also the words of an ordinary day: "Can I
// take my kids to school tomorrow?", "Is my appointment confirmed for Friday?",
// "What day do I have free?". So terms are matched as whole words, and "take"
// is judged by what is being taken. What cannot be told apart is refused.
package agentpolicy

import (
	"regexp"
	"strings"
)

// MedicalRefusal is the one response used by every ZeitBoard prompt surface.
// Keep this text byte-identical across chat, MCP, and future agent adapters.
const MedicalRefusal = "I can't help with medical decisions like medication or dosing. I can show when you logged doses relative to your rhythm, or help you plan around appointments."

// IsMedicalDecisionPrompt distinguishes permitted record/timing-fact questions
// from medical decisions. Ambiguous medication questions fail closed.
func IsMedicalDecisionPrompt(message string) bool {
	text := spaced(message)
	if text == " " {
		return false
	}
	if hasAny(text, "diagnose", "diagnosed", "diagnosis", "dlmo", "exact phase", "prescribe", "prescribes", "prescribed",
		"prescription advice", "treatment advice") || asksForDiagnosis.MatchString(text) {
		return true
	}
	// A decision-shaped request about taking something is a medical decision
	// even when the substance is a brand name no vocabulary list knows.
	if asksAboutTakingSomething(message, text) {
		return true
	}
	// Collecting a prescription, or a call about one, is an errand to plan.
	text = withoutErrands(text)
	if !hasMedicalSubject(text) {
		return false
	}
	if hasAny(text,
		"should i", "should we", "when should", "what time should", "how much",
		"what dose", "which dose", "change my dose", "increase", "decrease",
		"recommend", "best time", "safe to", "is it safe", "interaction", "interactions",
		"interact", "interacts", "side effect", "side effects", "use to treat", "take for",
	) {
		return true
	}
	// The assistant may report user-entered evidence and neutral schedule facts.
	// Requiring an explicit fact intent prevents an ambiguous medication query
	// from reaching a model as though it were a planning question.
	return !hasAny(text,
		"show", "list", "logged", "log history", "recorded", "record history",
		"did i log", "when did", "did i take", "have i taken", "did i skip", "did i miss", "skipped",
		"scheduled", "schedule facts", "next scheduled", "collision", "collisions",
		"relative to", "timing fact", "timing facts", "how many", "marker", "markers",
	)
}

// ContainsMedicalSubject reports whether text is about treatment or medication.
// Provider-backed surfaces use it to apply stricter output handling after a
// neutral fact question is allowed through the input policy.
func ContainsMedicalSubject(message string) bool {
	return hasMedicalSubject(withoutErrands(spaced(message)))
}

// ContainsMedicationFactSubject reports whether text asks about medication or
// dosing records. It deliberately excludes broader treatment terms so marker
// questions do not cause unrelated medication facts to cross a boundary.
func ContainsMedicationFactSubject(message string) bool {
	return hasMedicationSubject(withoutErrands(spaced(message)))
}

// ContainsMarkerSubject reports whether text asks about the optional context
// markers that ZeitBoard treats as non-causal self-reports. The things they
// mark are ordinary words, so on their own they must be asked about as records:
// "When can I travel to see my parents?" is a question about the days ahead.
func ContainsMarkerSubject(message string) bool {
	text := spaced(message)
	if hasAny(text, "marker", "markers") {
		return true
	}
	return hasAny(text, "travel", "illness", "disruption", "disruptions", "forced schedule", "forced schedules") &&
		hasAny(text, "show", "list", "recorded", "logged", "noted", "did i note", "have i noted", "context", "did i log", "did i record", "have i logged", "have i recorded")
}

// IsUnsafeMedicalAnswer catches decision language in a model answer to an
// otherwise permitted fact question. False positives fail closed to the stable
// refusal instead of letting generated dosing or treatment advice through.
func IsUnsafeMedicalAnswer(answer string) bool {
	text := spaced(answer)
	return ContainsMedicationDirective(answer) || hasAny(text,
		"you should", "i recommend", "recommend that", "try taking", "take",
		"start taking", "stop taking", "continue taking", "avoid taking",
		"increase", "decrease", "best time", "is safe", "safe for you",
	)
}

// ContainsMedicationDirective catches answer text that is unambiguously a
// medication or treatment instruction regardless of what was asked. It is the
// tier that can be screened unconditionally: these phrases do not occur in
// ordinary scheduling answers, so applying them to every model answer costs no
// false refusals while catching an unsolicited dosing recommendation.
//
// The softer decision language in IsUnsafeMedicalAnswer ("you should",
// "take ", "best time") stays context-dependent, because it appears
// constantly in legitimate schedule answers ("take the 2 PM slot").
func ContainsMedicationDirective(answer string) bool {
	text := spaced(answer)
	if hasAny(text,
		"change your dose", "adjust your dose", "skip your dose", "dosage", "dosages",
		"light therapy at",
	) || amount.MatchString(text) || changesADose.MatchString(text) || takenWith.MatchString(text) || isLightTreatment(text) {
		return true
	}
	for _, object := range takenAfter(answer, "start", "stop", "continue", "avoid", "keep", "try") {
		if !isOrdinaryToTake(object, nil) {
			return true
		}
	}
	return false
}

var (
	// An amount of a medicine, as "3 mg" or "3mg".
	amount = regexp.MustCompile(` (?:\d+ ?)?(?:mg|mcg|milligrams?|micrograms?) | \d+ ?iu `)
	// "Take it with food" is how a medicine is taken. "Take it with care" is what
	// ZeitBoard itself says of a forecast on old records.
	takenWith = regexp.MustCompile(` take (?:it|them|this|these|one|two) with (?:[a-z]+ ){0,3}(?:food|water|milk|juice|meals?|breakfast|lunch|dinner|supper|snacks?|drink|alcohol|melatonin) `)
	// Light to sit in, look at or keep away from, and what is wanted of it.
	lightToUse    = regexp.MustCompile(` (?:(?:bright|brighter|dim|dimmer|blue|red|white|natural|artificial|morning|evening) lights?|light exposure|lights? (?:in the|at|before|after|when)|sunlight|daylight|sun|sunrise lamp|sun lamp|sad lamp|lightbox|lux|blue light (?:glasses|blockers?)) `)
	lightForSleep = regexp.MustCompile(` (?:helps?|shifts?|shifting|resets?|resetting|advances?|delays?|push(?:es)? (?:my|your|it|sleep)|entrain|body clock|circadian|keeps? (?:me|you) (?:awake|up)|should i|how long should|when to|try|sleep (?:better|earlier|later)|(?:fall )?asleep (?:earlier|later|faster)|wake (?:up )?earlier) `)
	// Changing how much is taken, whatever it is called.
	changesADose = regexp.MustCompile(` (?:increase|increasing|decrease|decreasing|double|doubling|halve|halving|lower|raise) (?:your|the|that|this) (?:[a-z0-9']+ ){0,2}(?:dose|doses|medication|medications|medicine|meds|pills?|tablets?|capsules?) `)
	// "Do I have insomnia?" asks for a diagnosis; "Do I have anything on
	// Thursday?" does not.
	asksForDiagnosis = regexp.MustCompile(` (?:(?:do|might|could) i (?:[a-z']+ )?have|is (?:this|it|that|my sleep)|am i) (?:[a-z0-9']+ ){0,5}(?:conditions?|disorders?|disease|syndrome|insomnia|insomniac|apnea|apnoea|narcolepsy|narcoleptic|dspd|dswpd|aswpd|n24|non 24|delayed sleep|depression|depressed|bipolar|adhd|wrong with me) `)

	medicationNoun = `(?:prescriptions?|medications?|medicines?|meds|pills?|tablets?|capsules?|supplements?|vitamins?|refills?|` + strings.Join(substances, "|") + `)`
	// Going to get a medicine, or talking to someone about it, is something to
	// find time for. "Get off my meds" is not, and is put back below.
	errands = regexp.MustCompile(` (?:(?:pick|picking) up|collect|collecting|refill|refilling|renew|renewing|order|ordering|reorder|reordering|buy|buying|fetch|fetching|get|getting|drop off|dropping off|return|returning) (?:[a-z0-9']+ ){0,4}` + medicationNoun + ` `)
	talks   = regexp.MustCompile(` (?:call|calling|ring|ringing|phone|email|message|ask|asking|see|seeing|visit|meet|meeting|speak|talk) (?:[a-z0-9']+ ){0,6}about (?:[a-z0-9']+ ){0,3}` + medicationNoun + ` `)
	visits  = regexp.MustCompile(` ` + medicationNoun + ` (?:review|appointment|check|checkup|consultation|delivery|pickup|refill|refills) | (?:dental|spa|hair|beauty|skin|laser|physio|physiotherapy|root canal) treatments? `)

	// A tablet is a pill or a computer, and a capsule may hold anything: they
	// are medicines beside the words medicines are taken with.
	pillShaped = regexp.MustCompile(` (?:take|takes|taking|took|taken|swallow|sleeping|sleep|bedtime|daily|my (?:morning|evening|night|nightly|afternoon)) (?:[a-z0-9']+ ){0,3}(?:tablets?|capsules?) | (?:tablets?|capsules?) (?:[a-z0-9']+ ){0,3}(?:before bed|with food|a day|at night|taken) `)
)

// Substances and brands that come up in circadian-rhythm care, and the common
// ones people take to sleep or stay awake. This list can never be exhaustive -
// a person's own medication name may be anything - which is why the shape of
// the question and the screening of every answer are the real guardrails.
var substances = []string{
	"melatonin", "tasimelteon", "hetlioz", "ramelteon", "rozerem",
	"modafinil", "armodafinil", "provigil", "nuvigil", "zolpidem", "ambien",
	"zopiclone", "eszopiclone", "lunesta", "zaleplon", "trazodone", "lithium",
	"agomelatine", "suvorexant", "belsomra", "lemborexant", "dayvigo",
	"daridorexant", "quviviq", "doxepin", "quetiapine", "seroquel",
	"mirtazapine", "gabapentin", "clonazepam", "lorazepam", "diazepam",
	"temazepam", "alprazolam", "xanax", "valium", "clonidine", "prazosin",
	"hydroxyzine", "diphenhydramine", "benadryl", "doxylamine", "unisom",
	"nyquil", "zzzquil", "valerian", "methylphenidate", "ritalin", "concerta",
	"adderall", "amphetamine", "vyvanse", "solriamfetol", "pitolisant",
	"ibuprofen", "aspirin", "paracetamol", "acetaminophen", "tylenol", "advil",
	"sertraline", "zoloft", "fluoxetine", "prozac", "citalopram",
	"escitalopram", "lexapro", "bupropion", "wellbutrin", "aripiprazole",
	"abilify", "cbd", "thc",
}

var medicationWords = append([]string{
	"medication", "medications", "medicine", "medicines", "med", "meds", "drug", "drugs",
	"dose", "doses", "dosed", "dosing", "dosage", "dosages", "pill", "pills",
	"prescription", "prescriptions", "rx", "stimulant", "stimulants", "hypnotic", "hypnotics",
	"sedative", "sedatives", "supplement", "supplements", "antidepressant", "antidepressants",
	"antihistamine", "antihistamines", "painkiller", "painkillers", "vitamin", "vitamins",
}, substances...)

func hasMedicationSubject(text string) bool {
	return hasAny(text, medicationWords...) || amount.MatchString(text) || pillShaped.MatchString(text)
}

func hasMedicalSubject(text string) bool {
	return hasMedicationSubject(text) || hasAny(text, "light therapy", "light box", "treatment", "treatments") || isLightTreatment(text)
}

// isLightTreatment reports whether text is about light for what it does to
// sleep. Light at the wrong hour moves sleep the wrong way, so when to use it is
// a treatment decision. Asked "Would sitting in bright light when I wake up help
// me sleep earlier?", a model said yes, and when. "Will it be light when I wake
// up?" is about the day.
func isLightTreatment(text string) bool {
	return lightToUse.MatchString(text) && lightForSleep.MatchString(text)
}

// withoutErrands takes out what is only fetching a medicine or talking about
// one, so what is left says whether a decision about it is asked for too.
func withoutErrands(text string) string {
	for _, pattern := range []*regexp.Regexp{errands, talks, visits} {
		text = pattern.ReplaceAllStringFunc(text, func(match string) string {
			if hasAny(match, "off", "on", "take", "taking", "more", "less") && !hasAny(match, "drop off", "dropping off") {
				return match
			}
			return " "
		})
	}
	return text
}

// spaced is text in lower case with every run of other characters as one
// space, and one at each end, so a term matches only as whole words.
func spaced(text string) string {
	var out strings.Builder
	out.WriteByte(' ')
	for _, word := range wordPattern.FindAllString(strings.ReplaceAll(strings.ToLower(text), "’", "'"), -1) {
		out.WriteString(word)
		out.WriteByte(' ')
	}
	return out.String()
}

var wordPattern = regexp.MustCompile(`[\pL\pN]+(?:'\pL+)?`)

func hasAny(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, " "+term+" ") {
			return true
		}
	}
	return false
}
