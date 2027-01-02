package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QBANIN/multicatui/internal/config"
)

func jsonDecode(r *http.Request, v any) { json.NewDecoder(r.Body).Decode(v) }

func TestSendAndVerifyCode(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/auth/send-code":
			w.Write([]byte(`{"message":"Verification code sent"}`))
		case "/auth/verify-code":
			w.Write([]byte(`{"token":"tok-1","user":{"id":"u1"}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	if err := SendCode(context.Background(), srv.URL, "a@b.example"); err != nil {
		t.Fatalf("SendCode: %v", err)
	}
	tok, err := VerifyCode(context.Background(), srv.URL, "a@b.example", "123456")
	if err != nil || tok != "tok-1" {
		t.Fatalf("VerifyCode = %q, %v", tok, err)
	}
	if strings.Join(got, ",") != "POST /auth/send-code,POST /auth/verify-code" {
		t.Errorf("calls = %v", got)
	}
}

func TestVerifyCodeBadCodeAndNoToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		w.Write([]byte(`{"error":"invalid or expired code"}`))
	}))
	defer srv.Close()
	if _, err := VerifyCode(context.Background(), srv.URL, "a@b.example", "000000"); err == nil || !strings.Contains(err.Error(), "invalid or expired code") {
		t.Errorf("bad code err = %v", err)
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"user":{}}`))
	}))
	defer srv2.Close()
	if _, err := VerifyCode(context.Background(), srv2.URL, "a@b.example", "123456"); err == nil || !strings.Contains(err.Error(), "two-step") {
		t.Errorf("no token err = %v", err)
	}
}

func TestAuthGoogleAndTwoFactor(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := readAll(r)
		bodies = append(bodies, r.URL.Path+" "+string(b))
		switch r.URL.Path {
		case "/auth/google":
			w.WriteHeader(403)
			w.Write([]byte(`{"error":"two-step verification required","code":"two_factor_required","challenge":"ch-1","methods":["totp","recovery_code"],"expires_in":300}`))
		case "/auth/two-factor":
			w.Write([]byte(`{"token":"tok-2fa","user":{"id":"u1"}}`))
		case "/api/config":
			w.Write([]byte(`{"google_client_id":"gid-1","passkey_sign_in_available":true}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	if _, chal, err := GoogleLogin(context.Background(), srv.URL, "code1", "http://127.0.0.1:1/callback"); err != nil || chal == nil || chal.Challenge != "ch-1" || len(chal.Methods) != 2 {
		t.Fatalf("GoogleLogin chal=%+v err=%v", chal, err)
	}
	tok, err := CompleteTwoFactor(context.Background(), srv.URL, "ch-1", "totp", "123456", "", nil)
	if err != nil || tok != "tok-2fa" {
		t.Fatalf("CompleteTwoFactor=%q %v", tok, err)
	}
	cfg, err := FetchServerConfig(context.Background(), srv.URL)
	if err != nil || cfg.GoogleClientID != "gid-1" || !cfg.PasskeySignInAvailable {
		t.Fatalf("config=%+v %v", cfg, err)
	}
	if !strings.Contains(strings.Join(bodies, " "), `"challenge":"ch-1"`) {
		t.Errorf("bodies=%v", bodies)
	}
}

func TestAuthPasskeyBeginFinish(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/passkey/begin":
			w.Write([]byte(`{"ceremony":"pk-1","options":{"challenge":"abc"},"expires_in":60}`))
		case "/auth/passkey/finish":
			w.Write([]byte(`{"token":"tok-pk","user":{"id":"u9"}}`))
		case "/auth/two-factor/passkey":
			w.Write([]byte(`{"ceremony":"pk-2","options":{},"expires_in":60}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c, err := BeginPasskeySignIn(context.Background(), srv.URL)
	if err != nil || c.Ceremony != "pk-1" {
		t.Fatalf("begin=%+v %v", c, err)
	}
	tok, err := CompletePasskeySignIn(context.Background(), srv.URL, "pk-1", []byte(`{"id":"x"}`))
	if err != nil || tok != "tok-pk" {
		t.Fatalf("finish=%q %v", tok, err)
	}
	if c2, err := BeginTwoFactorPasskey(context.Background(), srv.URL, "ch-1"); err != nil || c2.Ceremony != "pk-2" {
		t.Fatalf("tf begin=%+v %v", c2, err)
	}
}

func TestGoogleLoginFlow(t *testing.T) {
	var gotRedirect string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/google":
			var body map[string]string
			jsonDecode(r, &body)
			gotRedirect = body["redirect_uri"]
			w.Write([]byte(`{"token":"tok-g","user":{"id":"u1"}}`))
		}
	}))
	defer srv.Close()
	open := func(u string) error {
		parsed, _ := url.Parse(u)
		q := parsed.Query()
		redirect, _ := url.Parse(q.Get("redirect_uri"))
		_, err := http.Get(redirect.Scheme + "://" + redirect.Host + "/callback?state=" + q.Get("state") + "&code=authcode")
		return err
	}
	tok, chal, err := GoogleLoginFlow(context.Background(), srv.URL, "gid-1", open)
	if err != nil || tok != "tok-g" || chal != nil {
		t.Fatalf("flow=%q %+v %v", tok, chal, err)
	}
	if !strings.HasPrefix(gotRedirect, "http://127.0.0.1:") {
		t.Errorf("redirect=%q", gotRedirect)
	}
	if !strings.Contains(GoogleAuthURL("id1", "http://127.0.0.1:9/callback", "st"), "response_type=code") {
		t.Error("auth url")
	}
}

func TestAuthClientUsesEnvTimeout(t *testing.T) {
	t.Setenv(config.EnvHTTPTimeout, "50ms")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	start := time.Now()
	if _, err := VerifyCode(context.Background(), srv.URL, "a@b.example", "123456"); err == nil {
		t.Fatal("VerifyCode: want timeout error")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("VerifyCode blocked %v", time.Since(start))
	}
}
