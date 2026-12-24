package history

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"non24.app/core/domain"
)

func TestBacktestMatrixMeasuresWindowTighteningOnTheSamePoints(t *testing.T) {
	sessions := make([]domain.SleepSession, 0, 30)
	start := time.Date(2023, 1, 1, 5, 0, 0, 0, time.UTC)
	for index := 0; index < 30; index++ {
		onset := start.Add(time.Duration(index) * (25*time.Hour + 5*time.Minute))
		instant := domain.MustZonedInstant(onset, "UTC")
		wake := domain.MustZonedInstant(onset.Add(8*time.Hour), "UTC")
		evidence := domain.Evidence{Acquisition: domain.AcquisitionImported, Status: domain.StatusObserved}
		sessions = append(sessions, domain.SleepSession{
			ID: domain.SleepSessionID(fmt.Sprintf("owner-%02d", index)),
			Intervals: []domain.SleepInterval{{
				Interval:      domain.TimeRange{Start: instant, End: wake},
				StartEvidence: evidence,
				EndEvidence:   evidence,
			}},
		})
	}
	summaries, err := RunBacktestMatrix(context.Background(), sessions)
	if err != nil {
		t.Fatal(err)
	}
	if len(summaries) != 3 || summaries[0].Evaluations != summaries[2].Evaluations {
		t.Fatalf("candidates did not evaluate identical points: %#v", summaries)
	}
	if summaries[2].MeanWindowWidthHours >= summaries[0].MeanWindowWidthHours {
		t.Fatalf("tightening candidate did not reduce mean window width: %#v", summaries)
	}
	markdown := FormatBacktestMarkdown(summaries)
	if !strings.Contains(markdown, "| baseline |") {
		t.Fatal("markdown report omitted baseline")
	}
	if !strings.Contains(markdown, "| baseline | none | 0 |") {
		t.Fatal("markdown report omitted refusal accounting")
	}
	if len(summaries[0].Distances) != 7 || !strings.Contains(markdown, "| baseline | 7 | ") {
		t.Fatal("markdown report omitted the forecasts made a week ahead")
	}
}
