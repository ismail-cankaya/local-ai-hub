// Package bridge remote-control'ün Windows ajanına eşleşmiş bir kumanda olarak bağlanır (ADR-0038).
package bridge

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	clientName  = "Yerel asistan"
	maxMessage  = 1 << 20
	dialTimeout = 3 * time.Second
	callTimeout = 10 * time.Second
	decideLimit = 125 * time.Second // ajan kararı 120 saniye bekler
)

var (
	ErrOff     = errors.New("remote-control bu bilgisayarda çalışmıyor")
	ErrCode    = errors.New("eşleştirme kodu yanlış ya da süresi dolmuş")
	ErrRefused = errors.New("eşleşme tamamlanmadı")
)

// agentError ajanın bildirdiği hatadır.
type agentError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *agentError) Error() string { return e.Code + ": " + e.Message }

func isCode(err error, code string) bool {
	var e *agentError
	return errors.As(err, &e) && e.Code == code
}

// client ajanla açık tek bir bağlantıdır; eşzamanlı kullanılmaz.
type client struct {
	ws          *websocket.Conn
	fingerprint [32]byte // TLS'te görülen sertifika
	next        int
}

// dial yalnızca bu bilgisayardaki ajana bağlanır. want doluysa sertifika ona uymak zorundadır.
func dial(ctx context.Context, port int, want []byte) (*client, error) {
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	c := &client{}
	transport := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, // sertifika kendinden imzalı; aşağıda parmak iziyle denetlenir
		VerifyConnection: func(s tls.ConnectionState) error {
			c.fingerprint = sum(s.PeerCertificates[0])
			if want != nil && !hmac.Equal(want, c.fingerprint[:]) {
				return errors.New("ajanın sertifikası eşleşmedeki değil")
			}
			return nil
		},
	}}
	ws, _, err := websocket.Dial(ctx, "wss://127.0.0.1:"+strconv.Itoa(port)+"/ws", &websocket.DialOptions{HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOff, err)
	}
	ws.SetReadLimit(maxMessage)
	c.ws = ws
	return c, nil
}

func sum(cert *x509.Certificate) [32]byte { return sha256.Sum256(cert.Raw) }

func (c *client) close() { _ = c.ws.Close(websocket.StatusNormalClosure, "") }

// call isteği gönderir ve aynı numaralı cevabı bekler; aradaki olayları atlar.
func (c *client) call(ctx context.Context, limit time.Duration, method string, params, out any) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if params == nil {
		params = struct{}{}
	}
	c.next++
	if err := wsjson.Write(ctx, c.ws, map[string]any{"id": c.next, "method": method, "params": params}); err != nil {
		return fmt.Errorf("%w: %v", ErrOff, err)
	}
	for {
		var in struct {
			ID     *int
			Result json.RawMessage
			Error  *agentError
		}
		if err := wsjson.Read(ctx, c.ws, &in); err != nil {
			return fmt.Errorf("%w: %v", ErrOff, err)
		}
		if in.ID == nil || *in.ID != c.next {
			continue
		}
		if in.Error != nil {
			return in.Error
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(in.Result, out)
	}
}

type hello struct {
	DeviceName string
	Paired     bool
}

func (c *client) hello(ctx context.Context, clientID, version, token string) (out hello, err error) {
	params := map[string]any{"protocolVersion": 1, "deviceId": clientID, "deviceName": clientName, "platform": "windows", "appVersion": version}
	if token != "" {
		params["token"] = token
	}
	return out, c.call(ctx, callTimeout, "hello", params, &out)
}

// begin kodu gönderir ve iki ekranda karşılaştırılacak sayıyı verir (remote-control protokolü, §6).
func (c *client) begin(ctx context.Context, clientID, code string) (check string, err error) {
	var first struct{ Commitment string }
	if err := c.call(ctx, callTimeout, "pairing.begin", map[string]any{"code": code, "clientId": clientID, "clientName": clientName, "platform": "windows"}, &first); err != nil {
		return "", err
	}
	mine := make([]byte, 32)
	_, _ = rand.Read(mine) // hata vermez
	var second struct{ Nonce string }
	if err := c.call(ctx, callTimeout, "pairing.reveal", map[string]any{"nonce": base64.RawURLEncoding.EncodeToString(mine)}, &second); err != nil {
		return "", err
	}
	theirs, err := base64.RawURLEncoding.DecodeString(second.Nonce)
	if err != nil || len(theirs) != 32 || !hmac.Equal([]byte(base64.RawURLEncoding.EncodeToString(commitment(theirs))), []byte(first.Commitment)) {
		return "", errors.New("ajanın taahhüdü tutmuyor")
	}
	return checkNumber(theirs, mine, c.fingerprint[:], clientID), nil
}

func commitment(theirs []byte) []byte {
	h := sha256.Sum256(append([]byte("rcontrol-commit-v1"), theirs...))
	return h[:]
}

func checkNumber(theirs, mine, fingerprint []byte, clientID string) string {
	mac := hmac.New(sha256.New, append(append([]byte{}, theirs...), mine...))
	mac.Write([]byte("rcontrol-sas-v1"))
	mac.Write(fingerprint)
	mac.Write([]byte(clientID))
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(mac.Sum(nil))%1_000_000)
}
