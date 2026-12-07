package auth

import (
	"context"
	"crypto/tls"
	"fmt"
	"html"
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

// ContactEmailInput carries sanitized metadata and content for one-way contact emails to admins.
type ContactEmailInput struct {
	Reason        string
	SenderName    string
	SenderEmail   string
	Subject       string
	Message       string
	PageURL       string
	UserID        string // empty for unsigned guests
	WorkspaceSlug string // optional
	SubmittedAt   time.Time
}

// ContactMailer defines the contract for sending contact support submissions to admins.
type ContactMailer interface {
	SendContactAdminEmail(ctx context.Context, toEmail string, input ContactEmailInput) error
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
	_, _ = fmt.Fprintf(&msg, "From: Traceline <%s>\r\n", sanitizeSMTPHeader(m.from))
	_, _ = fmt.Fprintf(&msg, "To: %s\r\n", sanitizeSMTPHeader(toEmail))
	_, _ = fmt.Fprintf(&msg, "Subject: %s\r\n", sanitizeSMTPHeader(subject))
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

	return m.sendRawMessage(ctx, toEmail, msg.String())
}

// SendContactAdminEmail builds and sends a one-way contact support email to the configured admin inbox.
func (m *MaildogMailer) SendContactAdminEmail(ctx context.Context, toEmail string, input ContactEmailInput) error {
	rawMsg, cleanTo := BuildContactAdminRawMessage(m.from, toEmail, input)
	return m.sendRawMessage(ctx, cleanTo, rawMsg)
}

// BuildContactAdminRawMessage formats a safe MIME contact support email with sanitized headers and escaped HTML.
func BuildContactAdminRawMessage(fromEmail, toEmail string, input ContactEmailInput) (string, string) {
	cleanFrom := sanitizeSMTPHeader(fromEmail)
	cleanTo := sanitizeSMTPHeader(toEmail)
	cleanSenderName := sanitizeSMTPHeader(input.SenderName)
	cleanSenderEmail := sanitizeSMTPHeader(input.SenderEmail)
	cleanSubject := sanitizeSMTPHeader(input.Subject)
	cleanPageURL := sanitizeSMTPHeader(input.PageURL)
	cleanWorkspaceSlug := sanitizeSMTPHeader(input.WorkspaceSlug)
	cleanUserID := sanitizeSMTPHeader(input.UserID)

	reasonLabel := contactReasonLabel(input.Reason)
	fullSubject := fmt.Sprintf("[Traceline Contact · %s] %s", reasonLabel, cleanSubject)
	submittedAt := input.SubmittedAt
	if submittedAt.IsZero() {
		submittedAt = time.Now().UTC()
	}

	authState := "Guest visitor"
	if cleanUserID != "" {
		authState = fmt.Sprintf("Signed-in user (%s)", cleanUserID)
	}
	workspaceLine := "None"
	if cleanWorkspaceSlug != "" {
		workspaceLine = cleanWorkspaceSlug
	}
	pageLine := "Not included"
	if cleanPageURL != "" {
		pageLine = cleanPageURL
	}

	boundary := "=====TRACELINE_CONTACT_BOUNDARY====="
	plainBody := fmt.Sprintf(
		"Traceline Support Contact Submission\r\n"+
			"====================================\r\n\r\n"+
			"Reason:      %s\r\n"+
			"From:        %s <%s>\r\n"+
			"Auth State:  %s\r\n"+
			"Workspace:   %s\r\n"+
			"Page URL:    %s\r\n"+
			"Submitted:   %s\r\n\r\n"+
			"Subject:     %s\r\n\r\n"+
			"Message:\r\n%s\r\n",
		reasonLabel,
		cleanSenderName,
		cleanSenderEmail,
		authState,
		workspaceLine,
		pageLine,
		submittedAt.UTC().Format(time.RFC3339),
		cleanSubject,
		input.Message,
	)

	escapedMsg := strings.ReplaceAll(html.EscapeString(input.Message), "\n", "<br>")
	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif; background-color: #121318; color: #e3e1e9; margin: 0; padding: 24px; }
  .card { max-width: 560px; margin: 0 auto; background-color: #1e1f25; border: 1px solid #34343a; border-radius: 12px; padding: 28px; }
  .logo { font-size: 18px; font-weight: 700; color: #ffffff; letter-spacing: -0.4px; margin-bottom: 16px; }
  .logo span { color: #5e6ad2; }
  .badge { display: inline-block; background-color: #2c2f44; color: #c0c3f2; font-size: 12px; font-weight: 600; padding: 4px 10px; border-radius: 999px; margin-bottom: 12px; }
  h2 { font-size: 17px; font-weight: 600; color: #ffffff; margin: 0 0 16px 0; }
  .meta { width: 100%%; border-collapse: collapse; margin-bottom: 20px; font-size: 13px; }
  .meta td { padding: 6px 0; border-bottom: 1px solid #2b2c33; vertical-align: top; }
  .meta td.k { color: #908f9e; width: 110px; font-weight: 500; }
  .meta td.v { color: #e3e1e9; word-break: break-word; }
  .message-box { background-color: #14151b; border: 1px solid #2e303b; border-radius: 8px; padding: 16px; font-size: 14px; line-height: 1.6; color: #e3e1e9; }
  .footer { font-size: 12px; color: #908f9e; margin-top: 20px; }
</style>
</head>
<body>
<div class="card">
  <div class="logo">Trace<span>line</span> Support</div>
  <div class="badge">%s</div>
  <h2>%s</h2>
  <table class="meta">
    <tr><td class="k">Sender</td><td class="v">%s &lt;%s&gt;</td></tr>
    <tr><td class="k">Account</td><td class="v">%s</td></tr>
    <tr><td class="k">Workspace</td><td class="v">%s</td></tr>
    <tr><td class="k">Page URL</td><td class="v">%s</td></tr>
    <tr><td class="k">Submitted</td><td class="v">%s</td></tr>
  </table>
  <div class="message-box">%s</div>
  <div class="footer">Reply directly to this email to reach the sender (Reply-To is set to %s).</div>
</div>
</body>
</html>`,
		html.EscapeString(reasonLabel),
		html.EscapeString(cleanSubject),
		html.EscapeString(cleanSenderName),
		html.EscapeString(cleanSenderEmail),
		html.EscapeString(authState),
		html.EscapeString(workspaceLine),
		html.EscapeString(pageLine),
		html.EscapeString(submittedAt.UTC().Format(time.RFC3339)),
		escapedMsg,
		html.EscapeString(cleanSenderEmail),
	)

	msg := strings.Builder{}
	_, _ = fmt.Fprintf(&msg, "From: Traceline Contact <%s>\r\n", cleanFrom)
	_, _ = fmt.Fprintf(&msg, "To: %s\r\n", cleanTo)
	_, _ = fmt.Fprintf(&msg, "Reply-To: %s\r\n", cleanSenderEmail)
	_, _ = fmt.Fprintf(&msg, "Subject: %s\r\n", sanitizeSMTPHeader(fullSubject))
	msg.WriteString("MIME-Version: 1.0\r\n")
	_, _ = fmt.Fprintf(&msg, "Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", boundary)

	_, _ = fmt.Fprintf(&msg, "--%s\r\n", boundary)
	msg.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	msg.WriteString(plainBody)
	msg.WriteString("\r\n\r\n")

	_, _ = fmt.Fprintf(&msg, "--%s\r\n", boundary)
	msg.WriteString("Content-Type: text/html; charset=utf-8\r\n\r\n")
	msg.WriteString(htmlBody)
	msg.WriteString("\r\n\r\n")

	_, _ = fmt.Fprintf(&msg, "--%s--\r\n", boundary)

	return msg.String(), cleanTo
}

func sanitizeSMTPHeader(val string) string {
	val = strings.ReplaceAll(val, "\r", "")
	val = strings.ReplaceAll(val, "\n", "")
	return strings.TrimSpace(val)
}

func contactReasonLabel(reason string) string {
	switch reason {
	case "bug_report":
		return "Bug Report"
	case "account_issue":
		return "Account / Access Issue"
	case "feature_request":
		return "Feature Request"
	case "security_abuse":
		return "Security / Abuse"
	case "general":
		return "General Inquiry"
	default:
		return "General Inquiry"
	}
}

func (m *MaildogMailer) sendRawMessage(ctx context.Context, toEmail, rawMsg string) error {
	addr := fmt.Sprintf("%s:%d", m.host, m.port)
	var auth smtp.Auth
	if m.username != "" {
		auth = smtp.PlainAuth("", m.username, m.password, m.host)
	}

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

	if err := client.Mail(sanitizeSMTPHeader(m.from)); err != nil {
		return fmt.Errorf("smtp mail from failed: %w", err)
	}
	if err := client.Rcpt(sanitizeSMTPHeader(toEmail)); err != nil {
		return fmt.Errorf("smtp rcpt to failed: %w", err)
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data failed: %w", err)
	}
	if _, err := w.Write([]byte(rawMsg)); err != nil {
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

// SentContactEmail records a contact submission email sent by MockMailer.
type SentContactEmail struct {
	To     string
	Input  ContactEmailInput
	SentAt time.Time
}

// MockMailer provides an in-memory mailer for deterministic unit tests.
type MockMailer struct {
	mu                sync.Mutex
	SentEmails        []SentEmail
	SentContactEmails []SentContactEmail
	ShouldFail        bool
}

// NewMockMailer creates a new MockMailer.
func NewMockMailer() *MockMailer {
	return &MockMailer{
		SentEmails:        make([]SentEmail, 0),
		SentContactEmails: make([]SentContactEmail, 0),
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

// SendContactAdminEmail records the contact email in memory or fails if configured to.
func (m *MockMailer) SendContactAdminEmail(ctx context.Context, toEmail string, input ContactEmailInput) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.ShouldFail {
		return fmt.Errorf("mock mailer: deliberate sending failure")
	}

	m.SentContactEmails = append(m.SentContactEmails, SentContactEmail{
		To:     toEmail,
		Input:  input,
		SentAt: time.Now(),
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

// GetLastContactEmail returns the most recently sent contact email, or nil if none sent.
func (m *MockMailer) GetLastContactEmail() *SentContactEmail {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.SentContactEmails) == 0 {
		return nil
	}
	last := m.SentContactEmails[len(m.SentContactEmails)-1]
	return &last
}
