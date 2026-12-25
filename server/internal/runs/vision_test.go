package runs

import (
	"context"
	"errors"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

type visionEngine struct {
	*stepEngine
	models []engine.Model
}

func (e visionEngine) Models(context.Context) ([]engine.Model, error) { return e.models, nil }

func TestImagesGoToAModelThatCanSee(t *testing.T) {
	m, s, step, chat := setup(t)
	m.engine = visionEngine{step, []engine.Model{{Name: "m"}, {Name: "goren", Vision: true}}}
	img, err := s.AddImage(ctx, store.LocalUserID, "image/png", 100, 100, []byte("piksel"))
	if err != nil {
		t.Fatal(err)
	}
	close(step.parts)
	turn, err := m.Send(ctx, store.LocalUserID, chat, "bu ne", "m", img.ID)
	if err != nil || turn.Assistant.Model != "goren" {
		t.Fatalf("%+v %v", turn.Assistant, err)
	}
	m.wg.Wait()
	last := step.last.Messages[len(step.last.Messages)-1]
	if step.last.Model != "goren" || len(last.Images) != 1 || string(last.Images[0]) != "piksel" {
		t.Fatalf("%+v", step.last)
	}
	// Görsel geçmişte kaldığı sürece sonraki soru da gören modele gider.
	turn, err = m.Send(ctx, store.LocalUserID, chat, "peki şu köşesi", "m")
	if err != nil || turn.Assistant.Model != "goren" {
		t.Fatalf("%+v %v", turn.Assistant, err)
	}
	m.wg.Wait()
}

func TestImageWithoutAVisionModelIsRefused(t *testing.T) {
	m, s, step, chat := setup(t)
	m.engine = visionEngine{step, []engine.Model{{Name: "m"}}}
	img, _ := s.AddImage(ctx, store.LocalUserID, "image/png", 100, 100, []byte("piksel"))
	if _, err := m.Send(ctx, store.LocalUserID, chat, "bu ne", "m", img.ID); !errors.Is(err, ErrNoVision) {
		t.Fatalf("%v", err)
	}
}

func TestImagesCountAgainstTheContext(t *testing.T) {
	big := []store.Image{{ID: "a", Width: 1600, Height: 1000}}
	path := []store.Message{{Role: "user", Content: "1", Images: big}, {Role: "assistant", Content: "x"},
		{Role: "user", Content: "2", Images: big}, {Role: "assistant", Content: "x"}, {Role: "user", Content: "3", Images: big}}
	out, _ := buildContext(path, "", 8192, func(store.Image) []byte { return []byte("p") })
	if len(out) != 4 || out[1].Content != "2" {
		t.Fatalf("%d mesaj sığdı sanıldı", len(out)-1)
	}
}
