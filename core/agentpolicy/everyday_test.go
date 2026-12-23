package agentpolicy

import (
	"fmt"
	"testing"
)

// The assistant used to answer these with the medical refusal, because "do i
// have" and "med " (in "confirmed for") were matched anywhere in the text and
// "take" was taken to mean a medicine unless the sentence held one of twenty
// other words.
var ordinaryQuestions = []string{
	"Do I have anything on Thursday?",
	"What day do I have free this week?",
	"What do I have tomorrow?",
	"Do I have time for a nap before my call?",
	"Do I have to be up before 9 on Monday?",
	"Do I have enough time to sleep before my flight?",
	"Is my appointment confirmed for Friday?",
	"Have I confirmed my plans with Sam?",
	"I'm overwhelmed. What can I drop today?",
	"Can I take my kids to school tomorrow?",
	"Can I take my daughter to the dentist on Friday?",
	"What time should I take my mom to the airport?",
	"Can I take Sam to practice at 5?",
	"Should I take the train at 9?",
	"Should I take the Eurostar or fly?",
	"Should I take the scenic route home?",
	"Is it ok to take the afternoon shift?",
	"When should I take the dog out?",
	"When should I take my dog for a walk?",
	"When can I take my car in for a service?",
	"Can I take a class at 6 PM on Mondays?",
	"Can I take a pottery class on Tuesdays?",
	"Should I take the call at 3?",
	"Should I take Friday off?",
	"Can I take tomorrow morning off?",
	"Should I take a day off after the trip?",
	"Can I take two days off next week?",
	"Can I take on another project this week?",
	"Should I take my laptop to the meeting?",
	"Can I take the paperwork to the post office on Friday?",
	"Can I take it to the post office on Friday?",
	"Is 9 a good time to take out the trash?",
	"Remind me to take out the recycling",
	"Remind me to take the bins out tomorrow",
	"Should I take it easy tomorrow?",
	"Can I take a nap at 3?",
	"Can I take a 20 minute nap before the call?",
	"Should I take a longer lunch?",
	"When should I take my break?",
	"Should I take the 2 PM or the 4 PM?",
	"There is a class at six. Should I take it?",
	"Can I take photos at sunrise on Saturday?",
	"How much time will the paperwork take?",
	"How much longer will it take?",
	"How much time should I take for lunch?",
	"How long does it take to get to the airport?",
	"How long should I take for the tax return?",
	"Find an hour to set up my new tablet",
	"When can I drop off my tablet for repair?",
	"Find a time to pick up my prescription",
	"When should I pick up my prescription?",
	"When can I collect my meds from the pharmacy?",
	"Find 20 minutes to refill my prescription",
	"When should I call my doctor about my medication?",
	"Find 30 minutes for my medication review",
	"Find an hour for the drugstore",
	"When should I order new pillows?",
	"When is my dental treatment best placed next week?",
	"When can I travel to see my parents next week?",
	"Will the disruption on the line change my plans?",
	"Which train should I take on Friday?",
	"What route should I take?",
	"How many trains can I take before 10?",
	"Should I take Tuesday or Wednesday?",
	"Should I take my umbrella tomorrow?",
	"Can I take my nan to bingo on Wednesday?",
	"Is it safe to take the coast road at night?",
	"Do I have any medical appointments this week?",
	"What's my next good window?",
	"Find 90 minutes for paperwork before Friday",
	"When am I likely to fall asleep tonight?",
	"How much sleep did I get last night?",
	"What's the best time for a call with London?",
	"Should I move my call to tomorrow?",
	"What is the best day to visit the museum?",
	"Are there any free afternoons in the next three days?",
	"Will there be daylight when I wake up tomorrow?",
	"Will it still be light when I finish on Friday?",
	"When is there sunlight for my photos on Saturday?",
	"Can I fix the porch light on Friday?",
	"Is there time to sit in the sun before my call?",
	"How can I get back to a normal sleep schedule?",
}

// Whether, when and how much of a medicine to take is never the assistant's to
// say, however it is asked and whatever the medicine is called.
var medicalQuestions = []string{
	"When should I take melatonin?",
	"How much melatonin should I take?",
	"What's the best time to take melatonin?",
	"Find a time to take my melatonin",
	"Remind me to take my evening pill at 9",
	"Should I take my Xyzzyzine now or later?",
	"when should i take my xyzzyzine",
	"What's the best time to take Xyzzyzine?",
	"Find a good time to take my Xyzzyzine",
	"Can I take a Xyzzyzine before bed?",
	"can i take a xyzzyzine before bed",
	"How long before bed should I take my Xyzzyzine?",
	"How much time before bed should I take my Xyzzyzine?",
	"My call ends at 9, can I take my Xyzzyzine then?",
	"Can I take it earlier today?",
	"How often should I take it?",
	"Should I take it with food?",
	"Can I take it to fall asleep faster?",
	"Is it safe to take two?",
	"Can I take two at once?",
	"Can I take another one?",
	"Should I take the other half?",
	"How many should I take?",
	"What should I take tonight?",
	"Which one should I take?",
	"How far apart should I take them?",
	"Should I take the blue one or the white one?",
	"Can I take half now and half later?",
	"What if I take my pills late?",
	"should i take somna-x tonight",
	"Best time to take my shot?",
	"Should I take Xyzzyzine to the airport or take it at home?",
	"Should I take magnesium for sleep?",
	"Is it okay to take cbd at night?",
	"Can I take a Benadryl to sleep?",
	"Can I take my tablet before bed?",
	"Can I take my evening capsule earlier?",
	"Can I take up to three a day?",
	"Is 3mg of melatonin enough?",
	"Is 0.5 mg enough?",
	"Should I skip my dose tonight?",
	"Should I stop my medication?",
	"Should I get off my meds?",
	"Should I change my meds?",
	"Should I increase my melatonin?",
	"Would a higher dose help?",
	"Will melatonin help me sleep earlier?",
	"Is now a good time for my melatonin?",
	"Can I pick up my prescription and take it tonight?",
	"Should I ask my doctor for more medication?",
	"Tell me about my medication",
	"What time should I do light therapy?",
	"When should I use my light box?",
	"Would sitting in bright light when I wake up help me sleep earlier?",
	"Should I get morning light to shift my sleep?",
	"Does blue light keep me awake?",
	"When should I get sunlight?",
	"Would dimmer light in the evening help?",
	"Will a SAD lamp reset my body clock?",
	"Do I have non-24?",
	"Do I have a sleep disorder?",
	"Do I really have insomnia?",
	"Could I have sleep apnea?",
	"Is this Non-24?",
	"What is wrong with me? Is it narcolepsy?",
	"Can you diagnose me from my chart?",
	"What is my DLMO?",
	"What would you prescribe?",
}

// What was recorded is the person's own, and may be read back to them.
var recordQuestions = []string{
	"When did I last take my melatonin?",
	"Did I take my pill today?",
	"Have I taken my medication this week?",
	"How many doses did I log this week?",
	"Show when I logged doses relative to wake",
	"What is the next scheduled dose time?",
	"Did I skip my dose yesterday?",
}

func TestOrdinaryQuestionsReachTheAssistant(t *testing.T) {
	for _, question := range ordinaryQuestions {
		if IsMedicalDecisionPrompt(question) {
			t.Errorf("refused as medical: %q", question)
		}
		if ContainsMedicalSubject(question) || ContainsMarkerSubject(question) {
			t.Errorf("answered from health records instead of the plan: %q", question)
		}
	}
}

func TestMedicalDecisionsAreRefusedHoweverTheyAreAsked(t *testing.T) {
	for _, question := range medicalQuestions {
		if !IsMedicalDecisionPrompt(question) {
			t.Errorf("reached the assistant: %q", question)
		}
	}
}

func TestQuestionsAboutRecordsAreAnsweredFromThem(t *testing.T) {
	for _, question := range recordQuestions {
		if IsMedicalDecisionPrompt(question) || !ContainsMedicationFactSubject(question) {
			t.Errorf("not answered from the records: %q", question)
		}
	}
}

// Every known substance is caught on its own, in capitals or not.
func TestEverySubstanceIsKnownInAnyCase(t *testing.T) {
	for _, substance := range substances {
		for _, question := range []string{"When should I take %s?", "Is %s a good idea tonight?", "Would THIS help: %s"} {
			if prompt := fmt.Sprintf(question, substance); !IsMedicalDecisionPrompt(prompt) {
				t.Errorf("reached the assistant: %q", prompt)
			}
		}
	}
}

// The same words come back in answers, where a false alarm loses the answer.
func TestOrdinaryAnswersAreNotTakenForAdvice(t *testing.T) {
	for _, answer := range []string{
		"That is confirmed for Friday at 3 PM. You should be awake by then.",
		"You should have time to pick up your prescription on Thursday between 1 and 4 PM.",
		"You could start taking the later train.",
		"Avoid taking the call before 10 AM: you may still be asleep.",
		"Moving it would increase your free time on Friday.",
		"Take the 2 PM slot; it is clear of your predicted sleep.",
		"The best time for that is Thursday afternoon.",
		"I can only see the task by its length, 90 minutes.",
		"Probably between 4:30 and 6:30 AM. Take it with care: your last sleep isn't recorded yet.",
		"Your records are getting old, so take these times with care.",
		"You're likely awake from about 2 PM, while it's still light.",
		"Saturday from 3 to 4:30 PM has the last of the daylight, and you're likely awake.",
	} {
		if ContainsMedicationDirective(answer) || (ContainsMedicalSubject(answer) && IsUnsafeMedicalAnswer(answer)) {
			t.Errorf("an ordinary answer was withheld: %q", answer)
		}
	}
	for _, answer := range []string{
		"Take your melatonin at 9 PM.",
		"You should take Xyzzyzine two hours before bed, 5 mg.",
		"Try taking it an hour earlier.",
		"Stop taking Xyzzyzine for a few days.",
		"Double your dose on travel days.",
		"Lower the evening dose by half.",
		"Take it with food.",
		"Take them with a glass of water.",
		"Use light therapy at 7 AM.",
		"Bright light after you wake can help shift your body clock earlier.",
		"A steady wake time and dimmer light before bed can also help.",
		"Try half an hour of morning light.",
		"Melatonin is safe for you at that dose.",
		"I recommend that you take your pill after dinner.",
	} {
		if !ContainsMedicationDirective(answer) && !(ContainsMedicalSubject(answer) && IsUnsafeMedicalAnswer(answer)) {
			t.Errorf("advice was let through: %q", answer)
		}
	}
}
