package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

var (
	mediaActions = map[string]string{"durdur": "pause", "devam": "play", "sonraki": "next", "önceki": "previous"}
	powerActions = map[string]string{"uyut": "power.sleep", "kilitle": "power.lock"}
	stateNames   = map[string]string{"playing": "çalıyor", "paused": "duraklatıldı", "stopped": "durdu"}
)

type sound struct {
	Volume int
	Muted  bool
}

func (s sound) String() string {
	if s.Muted {
		return fmt.Sprintf("Ses kapalı (düzey %d).", s.Volume)
	}
	return fmt.Sprintf("Ses düzeyi %d.", s.Volume)
}

// Tools eşleşme varken yalnızca bilgisayarın sahibine açılan araçlardır.
func (b *Bridge) Tools() []tools.Tool {
	ready := func(ctx context.Context, c tools.Call) bool {
		_, ok, err := b.link(ctx)
		return err == nil && ok && c.UserID == store.LocalUserID
	}
	tool := func(name string, level tools.Level, about, parameters string, run func(ctx context.Context, c *client, args json.RawMessage) (string, error)) tools.Tool {
		return tools.Tool{Name: name, Level: level, Ready: ready, Description: about, Parameters: json.RawMessage(parameters),
			Run: func(ctx context.Context, call tools.Call) (tools.Result, error) {
				c, err := b.open(ctx)
				if err != nil {
					return tools.Result{}, explain(err)
				}
				defer c.close()
				text, err := run(ctx, c, call.Args)
				return tools.Result{Text: text}, explain(err)
			}}
	}
	status := tool("pc_status", tools.Read, "Bu bilgisayarın ses düzeyini ve çalan medyayı söyler.", `{"type":"object","properties":{}}`, status)
	status.Private = true
	return []tools.Tool{
		status,
		tool("pc_sound", tools.Write, "Bu bilgisayarın ses düzeyini ayarlar ya da sesi kapatıp açar.",
			`{"type":"object","properties":{"level":{"type":"integer","minimum":0,"maximum":100},"mute":{"type":"boolean","description":"true: sesi kapat, false: sesi aç"}}}`, setSound),
		tool("pc_media", tools.Write, "Bu bilgisayarda çalan müziği ya da videoyu yönetir.",
			`{"type":"object","properties":{"action":{"type":"string","enum":["durdur","devam","sonraki","önceki"]}},"required":["action"]}`,
			func(ctx context.Context, c *client, args json.RawMessage) (string, error) {
				action, err := choice(args, mediaActions)
				if err != nil {
					return "", err
				}
				return "Yapıldı.", c.call(ctx, callTimeout, "media.control", map[string]any{"action": action}, nil)
			}),
		tool("pc_open_app", tools.Execute, "Bu bilgisayarda kurulu bir uygulamayı açar.",
			`{"type":"object","properties":{"name":{"type":"string","description":"Uygulamanın adı, örneğin Spotify"}},"required":["name"]}`, openApp),
		tool("pc_power", tools.Execute, "Bu bilgisayarı uyutur ya da kilitler.",
			`{"type":"object","properties":{"action":{"type":"string","enum":["uyut","kilitle"]}},"required":["action"]}`,
			func(ctx context.Context, c *client, args json.RawMessage) (string, error) {
				method, err := choice(args, powerActions)
				if err != nil {
					return "", err
				}
				return "Yapıldı.", c.call(ctx, callTimeout, method, nil, nil)
			}),
	}
}

func choice(args json.RawMessage, options map[string]string) (string, error) {
	var in struct{ Action string }
	if err := tools.Decode(args, &in); err != nil {
		return "", err
	}
	v, ok := options[strings.TrimSpace(in.Action)]
	if !ok {
		return "", fmt.Errorf("action şunlardan biri olmalı: %s", strings.Join(slices.Sorted(maps.Keys(options)), ", "))
	}
	return v, nil
}

func status(ctx context.Context, c *client, _ json.RawMessage) (string, error) {
	var s sound
	if err := c.call(ctx, callTimeout, "audio.get", nil, &s); err != nil {
		return "", err
	}
	var m struct {
		Active                bool
		Title, Artist, Status string
	}
	// Eski ajan medya bilgisini tanımaz; ses düzeyi yine söylenir.
	if err := c.call(ctx, callTimeout, "media.get", nil, &m); err != nil && !isCode(err, "unknown_method") && !isCode(err, "unavailable") {
		return "", err
	}
	if !m.Active {
		return s.String() + " Çalan medya yok.", nil
	}
	name := strings.Trim(m.Artist+" - "+m.Title, " -")
	return fmt.Sprintf("%s Medya (%s): %s", s, stateNames[m.Status], name), nil
}

func setSound(ctx context.Context, c *client, args json.RawMessage) (string, error) {
	var in struct {
		Level *int
		Mute  *bool
	}
	if err := tools.Decode(args, &in); err != nil {
		return "", err
	}
	if in.Level == nil && in.Mute == nil {
		return "", errors.New("level ya da mute gerekli")
	}
	var s sound
	if in.Level != nil {
		if *in.Level < 0 || *in.Level > 100 {
			return "", errors.New("level 0 ile 100 arasında olmalı")
		}
		if err := c.call(ctx, callTimeout, "audio.set", map[string]any{"volume": *in.Level}, &s); err != nil {
			return "", err
		}
	}
	if in.Mute != nil {
		if err := c.call(ctx, callTimeout, "audio.mute", map[string]any{"muted": *in.Mute}, &s); err != nil {
			return "", err
		}
	}
	return s.String(), nil
}

type app struct{ ID, Name string }

func openApp(ctx context.Context, c *client, args json.RawMessage) (string, error) {
	var in struct{ Name string }
	if err := tools.Decode(args, &in); err != nil {
		return "", err
	}
	if fold(in.Name) == "" {
		return "", errors.New("name gerekli")
	}
	var list struct {
		Ready bool
		Apps  []app
	}
	for try := 0; ; try++ {
		if err := c.call(ctx, callTimeout, "app.list", nil, &list); err != nil {
			return "", err
		}
		if list.Ready {
			break
		}
		if try == 10 {
			return "", errors.New("uygulama listesi henüz hazır değil, biraz sonra yeniden dene")
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
	found := match(list.Apps, in.Name)
	switch len(found) {
	case 0:
		return "Bu adda kurulu bir uygulama yok.", nil
	case 1:
		return found[0].Name + " açılıyor.", c.call(ctx, callTimeout, "app.launch", map[string]any{"id": found[0].ID}, nil)
	}
	names := make([]string, 0, 10)
	for _, a := range found[:min(len(found), 10)] {
		names = append(names, a.Name)
	}
	return "Hiçbiri açılmadı, birden çok uygulama uyuyor. Kullanıcıya hangisini istediğini sor: " + strings.Join(names, ", "), nil
}

// match adı tam tutanı, yoksa içinde geçenleri verir.
func match(apps []app, name string) (found []app) {
	want := fold(name)
	for _, a := range apps {
		if fold(a.Name) == want {
			return []app{a}
		}
	}
	for _, a := range apps {
		if strings.Contains(fold(a.Name), want) {
			found = append(found, a)
		}
	}
	return found
}

// fold büyük-küçük harf ve ı/i ayrımını kaldırır: model "spotıfy" ya da "SPOTIFY" yazabilir.
func fold(s string) string {
	s = strings.ToLowerSpecial(unicode.TurkishCase, strings.TrimSpace(s))
	return strings.ReplaceAll(s, "ı", "i")
}

// explain ajanın hatasını modelin kullanıcıya söyleyebileceği dile çevirir.
func explain(err error) error {
	var e *agentError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrOff):
		return ErrOff
	case !errors.As(err, &e):
		return err
	}
	switch e.Code {
	case "unauthorized":
		return errors.New("remote-control bu asistanın eşleşmesini kaldırmış; Bağlantılar sayfasından yeniden eşleştirilmeli")
	case "unavailable":
		return errors.New("şu an yapılamıyor; bilgisayarda açık oturum olmayabilir")
	case "permission_denied":
		return errors.New("Windows ya da remote-control buna izin vermedi")
	case "not_found":
		return errors.New("çalan medya yok")
	case "unknown_method":
		return errors.New("kurulu remote-control sürümü bunu desteklemiyor")
	}
	return fmt.Errorf("remote-control hata bildirdi (%s)", e.Code)
}
