package platform

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestBuildMessage(t *testing.T) {
	msg, err := buildMessage("JarLynx <noreply@jarlynx.example>", "user@example.com", "Verify your email", "hola\n")
	if err != nil {
		t.Fatalf("buildMessage: %v", err)
	}
	s := string(msg)
	for _, want := range []string{
		"From: JarLynx <noreply@jarlynx.example>\r\n",
		"To: user@example.com\r\n",
		"Subject: Verify your email\r\n",
		"Content-Type: text/plain; charset=UTF-8\r\n",
		"\r\n\r\nhola\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("mensaje sin %q:\n%s", want, s)
		}
	}
}

func TestBuildMessageRejectsHeaderInjection(t *testing.T) {
	cases := []struct{ from, to, subject string }{
		{"a@b.c\r\nBcc: x@y.z", "user@example.com", "hola"},
		{"a@b.c", "user@example.com\nBcc: x@y.z", "hola"},
		{"a@b.c", "user@example.com", "hola\r\nInjected: sí"},
	}
	for _, tc := range cases {
		if _, err := buildMessage(tc.from, tc.to, tc.subject, "cuerpo"); err == nil {
			t.Errorf("debió rechazar cabecera con salto de línea: from=%q to=%q subject=%q", tc.from, tc.to, tc.subject)
		}
	}
}

func TestLogMailerNeverFails(t *testing.T) {
	m := LogMailer{}
	if err := m.Send(context.Background(), "user@example.com", "Asunto", "cuerpo con token-secreto"); err != nil {
		t.Errorf("LogMailer no debe fallar: %v", err)
	}
}

func TestSMTPMailerUnreachableHost(t *testing.T) {
	m := &SMTPMailer{Host: "127.0.0.1", Port: 1, From: "noreply@jarlynx.example", TLS: false}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Send(ctx, "user@example.com", "Asunto", "cuerpo"); err == nil {
		t.Error("enviar a un puerto cerrado debe devolver error")
	}
}

func TestSMTPMailerRejectsInjectionWithoutNetwork(t *testing.T) {
	m := &SMTPMailer{Host: "127.0.0.1", Port: 25, From: "noreply@jarlynx.example"}
	err := m.Send(context.Background(), "user@example.com\r\nBcc: x@y.z", "Asunto", "cuerpo")
	if err == nil {
		t.Error("debe rechazar el destinatario con inyección antes de marcar")
	}
}
