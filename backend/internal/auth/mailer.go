package auth

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// Mailer defines the contract for sending transactional emails.
type Mailer interface {
	SendPasswordResetEmail(ctx context.Context, toEmail, resetLink string) error
}

// MaildogMailer sends emails via the Maildog SMTP sandbox.
type MaildogMailer struct {
	host     string
	port     int
	username string
	password string
	from     string
}

// NewMaildogMailer creates a new Maildog SMTP mailer.
func NewMaildogMailer(host string, port int, username, password, from string) *MaildogMailer {
	if from == "" {
		from = "no-reply@traceline.app"
	}
	return &MaildogMailer{
		host:     host,
		port:     port,
		username: username,
		password: password,
		from:     from,
	}
}

// SendPasswordResetEmail sends a password reset message via Maildog SMTP sandbox.
func (m *MaildogMailer) SendPasswordResetEmail(ctx context.Context, toEmail, resetLink string) error {
	addr := fmt.Sprintf("%s:%d", m.host, m.port)
	var auth smtp.Auth
	if m.username != "" {
		auth = smtp.PlainAuth("", m.username, m.password, m.host)
	}

	subject := "Reset your Traceline password"
	boundary := "=====TRACELINE_MULTIPART_BOUNDARY====="

	// Plain text alternative
	plainBody := fmt.Sprintf(
		"Hello,\r\n\r\n"+
			"We received a request to reset your Traceline password.\r\n"+
			"Please use the following link to set a new password:\r\n"+
			"%s\r\n\r\n"+
			"This link will expire in 1 hour.\r\n"+
			"If you did not request this, you can safely ignore this email.\r\n\r\n"+
			"— The Traceline Team",
		resetLink,
	)

	// HTML body matching the Linear dark aesthetic
	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif; background-color: #121318; color: #e3e1e9; margin: 0; padding: 24px; }
  .card { max-width: 480px; margin: 0 auto; background-color: #1e1f25; border: 1px solid #34343a; border-radius: 12px; padding: 32px; }
  .logo { font-size: 20px; font-weight: 700; color: #ffffff; letter-spacing: -0.5px; margin-bottom: 24px; }
  .logo span { color: #5e6ad2; }
  h2 { font-size: 18px; font-weight: 600; color: #ffffff; margin-top: 0; }
  p { font-size: 14px; line-height: 1.6; color: #c6c5d5; }
  .btn { display: inline-block; background-color: #5e6ad2; color: #ffffff !important; font-size: 13px; font-weight: 600; text-decoration: none; padding: 10px 20px; border-radius: 8px; margin: 20px 0; }
  .footer { font-size: 12px; color: #908f9e; border-top: 1px solid #34343a; padding-top: 16px; margin-top: 24px; }
  .link-break { word-break: break-all; color: #5e6ad2; font-size: 12px; }
</style>
</head>
<body>
<div class="card">
  <div class="logo">Trace<span>line</span></div>
  <h2>Reset your password</h2>
  <p>We received a request to reset the password for your Traceline account. Click the button below to choose a new password:</p>
  <div>
    <a href="%s" class="btn">Reset Password</a>
  </div>
  <p>If the button doesn't work, copy and paste this link into your browser:</p>
  <p class="link-break">%s</p>
  <div class="footer">
    <p>This link will expire in 1 hour. If you didn't request a password reset, you can safely ignore this message.</p>
  </div>
</div>
</body>
</html>`, resetLink, resetLink)

	msg := strings.Builder{}
	_, _ = fmt.Fprintf(&msg, "From: Traceline <%s>\r\n", m.from)
	_, _ = fmt.Fprintf(&msg, "To: %s\r\n", toEmail)
	_, _ = fmt.Fprintf(&msg, "Subject: %s\r\n", subject)
	msg.WriteString("MIME-Version: 1.0\r\n")
	_, _ = fmt.Fprintf(&msg, "Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", boundary)

	// Plain text part
	_, _ = fmt.Fprintf(&msg, "--%s\r\n", boundary)
	msg.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	msg.WriteString(plainBody)
	msg.WriteString("\r\n\r\n")

	// HTML part
	_, _ = fmt.Fprintf(&msg, "--%s\r\n", boundary)
	msg.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
	msg.WriteString(htmlBody)
	msg.WriteString("\r\n\r\n")

	_, _ = fmt.Fprintf(&msg, "--%s--\r\n", boundary)

	// Context and timeout aware SMTP dispatch
	dialCtx := ctx
	var cancel context.CancelFunc
	if _, hasDeadline := dialCtx.Deadline(); !hasDeadline {
		dialCtx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}

	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(dialCtx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to connect to maildog smtp (%s): %w", addr, err)
	}

	// Ensure connection is aborted if context is cancelled
	connClosed := make(chan struct{})
	go func() {
		select {
		case <-dialCtx.Done():
			_ = conn.Close()
		case <-connClosed:
		}
	}()
	defer close(connClosed)

	client, err := smtp.NewClient(conn, m.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client initialization failed: %w", err)
	}
	defer func() { _ = client.Close() }()

	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsConfig := &tls.Config{ServerName: m.host}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("smtp starttls failed: %w", err)
		}
	}

	if auth != nil {
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("smtp authentication failed: %w", err)
			}
		}
	}

	if err := client.Mail(m.from); err != nil {
		return fmt.Errorf("smtp mail from failed: %w", err)
	}
	if err := client.Rcpt(toEmail); err != nil {
		return fmt.Errorf("smtp rcpt to failed: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data failed: %w", err)
	}
	if _, err := w.Write([]byte(msg.String())); err != nil {
		return fmt.Errorf("smtp write body failed: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data writer failed: %w", err)
	}

	return client.Quit()
}

// SentEmail records an email sent by MockMailer.
type SentEmail struct {
	To        string
	ResetLink string
	SentAt    time.Time
}

// MockMailer provides an in-memory mailer for deterministic unit tests.
type MockMailer struct {
	mu         sync.Mutex
	SentEmails []SentEmail
	ShouldFail bool
}

// NewMockMailer creates a new MockMailer.
func NewMockMailer() *MockMailer {
	return &MockMailer{
		SentEmails: make([]SentEmail, 0),
	}
}

// SendPasswordResetEmail records the email in memory or fails if configured to.
func (m *MockMailer) SendPasswordResetEmail(ctx context.Context, toEmail, resetLink string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.ShouldFail {
		return fmt.Errorf("mock mailer: deliberate sending failure")
	}

	m.SentEmails = append(m.SentEmails, SentEmail{
		To:        toEmail,
		ResetLink: resetLink,
		SentAt:    time.Now(),
	})
	return nil
}

// GetLastEmail returns the most recently sent email, or nil if none sent.
func (m *MockMailer) GetLastEmail() *SentEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.SentEmails) == 0 {
		return nil
	}
	last := m.SentEmails[len(m.SentEmails)-1]
	return &last
}
