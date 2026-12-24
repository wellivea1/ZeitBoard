package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"non24.app/core/agentpolicy"
	"non24.app/core/mcptest"
	"non24.app/desktop/internal/localagent"
)

const asLocalBridge = "ZEITBOARD_TEST_AS_LOCAL_BRIDGE"

// bridgeIfAsked is this test program run again as zeitboard-local-mcp, which
// does no more than this either.
func bridgeIfAsked() {
	if os.Getenv(asLocalBridge) == "" {
		return
	}
	if err := localagent.RunBridge(context.Background(), os.Stdin, os.Stdout, os.Stderr); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// The path of an assistant's program on this computer, such as one that is
// spoken to: it reads, asks, and suggests a dose. It decides nothing, and its
// session carries on when ZeitBoard is started again.
func TestAnAssistantOnThisComputerUsesZeitBoard(t *testing.T) {
	app := newTestApp(t)
	seedSleepEntries(t, app, 12)
	medications, err := app.AddMedication(MedicationInput{Label: "Synthetic tablet"})
	if err != nil {
		t.Fatal(err)
	}
	app.startLocalAgent(context.Background())
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	assistant := mcptest.Start(t, program, asLocalBridge+"=1", localagent.DescriptorEnv+"="+filepath.Join(app.configDir, localagent.DescriptorFileName))
	assistant.Offers("get_status", "get_snapshot", "ask_zeitboard_facts", "get_appearance", "propose_log_dose")

	var status struct {
		Running bool `json:"running"`
	}
	assistant.Use("get_status", nil, &status)
	type snapshot struct {
		SchemaVersion string `json:"schema_version"`
		Rhythm        struct {
			Status string `json:"status"`
		} `json:"rhythm"`
		Medication struct {
			Waiting int `json:"pending_dose_proposals"`
		} `json:"medication"`
	}
	var before, after snapshot
	assistant.Use("get_snapshot", nil, &before)
	if !status.Running || before.SchemaVersion != "v1" || before.Rhythm.Status == "" {
		t.Fatalf("it says %+v and %+v", status, before)
	}
	var answer struct {
		Result string `json:"result"`
		Answer string `json:"answer"`
	}
	assistant.Use("ask_zeitboard_facts", map[string]any{"message": "When am I likely to wake up next?"}, &answer)
	if answer.Result != "facts" {
		t.Fatalf("a question about waking gave %+v", answer)
	}
	assistant.Use("ask_zeitboard_facts", map[string]any{"message": "When should I take melatonin?"}, &answer)
	if answer.Answer != agentpolicy.MedicalRefusal {
		t.Fatalf("a question about a dose gave %q", answer.Answer)
	}
	assistant.Use("propose_log_dose", map[string]any{"target": map[string]any{"medication_id": medications.Medications[0].MedicationID, "status": "taken"}}, &answer)
	assistant.Use("get_snapshot", nil, &after)
	if answer.Result != "proposed" || after.Medication.Waiting != before.Medication.Waiting+1 {
		t.Fatalf("the dose does not wait for the owner: %+v, %d waiting", answer, after.Medication.Waiting)
	}

	app.stopLocalAgent(context.Background())
	app.startLocalAgent(context.Background())
	t.Cleanup(func() { app.stopLocalAgent(context.Background()) })
	assistant.Use("get_status", nil, &status)
}
