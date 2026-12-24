package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
