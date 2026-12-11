package system

import (
	"fmt"
	"net/smtp"
	"strings"
)

// EmailConfig holds SMTP configuration.
type EmailConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	FromName string
}

// EmailMessage represents an email message.
type EmailMessage struct {
	To          []string
	CC          []string
	BCC         []string
	Subject     string
	Body        string
	HTML        bool
	Attachments []EmailAttachment
}

// EmailAttachment represents an email attachment.
type EmailAttachment struct {
	Filename string
	Content  []byte
	MimeType string
}

// EmailSender sends emails via SMTP.
type EmailSender struct {
	config EmailConfig
}

// NewEmailSender creates a new email sender.
func NewEmailSender(config EmailConfig) *EmailSender {
	if config.Port == 0 {
		config.Port = 587
	}
	if config.FromName == "" {
		config.FromName = config.From
	}
	return &EmailSender{config: config}
}

// Send sends an email.
func (s *EmailSender) Send(msg EmailMessage) error {
	if len(msg.To) == 0 {
		return fmt.Errorf("no recipients specified")
	}

	addr := fmt.Sprintf("%s:%d", s.config.Host, s.config.Port)

	auth := smtp.PlainAuth("", s.config.Username, s.config.Password, s.config.Host)

	// Build message
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("From: %s <%s>\r\n", s.config.FromName, s.config.From))
	buf.WriteString(fmt.Sprintf("To: %s\r\n", strings.Join(msg.To, ", ")))
	if len(msg.CC) > 0 {
		buf.WriteString(fmt.Sprintf("Cc: %s\r\n", strings.Join(msg.CC, ", ")))
	}
	buf.WriteString(fmt.Sprintf("Subject: %s\r\n", msg.Subject))
	buf.WriteString("MIME-Version: 1.0\r\n")

	if msg.HTML {
		buf.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	} else {
		buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	}
	buf.WriteString("\r\n")
	buf.WriteString(msg.Body)
	buf.WriteString("\r\n")

	recipients := append([]string{}, msg.To...)
	recipients = append(recipients, msg.CC...)
	recipients = append(recipients, msg.BCC...)

	return smtp.SendMail(addr, auth, s.config.From, recipients, []byte(buf.String()))
}

// SendHTML sends an HTML email.
func (s *EmailSender) SendHTML(to []string, subject, htmlBody string) error {
	return s.Send(EmailMessage{
		To:      to,
		Subject: subject,
		Body:    htmlBody,
		HTML:    true,
	})
}

// SendText sends a plain text email.
func (s *EmailSender) SendText(to []string, subject, textBody string) error {
	return s.Send(EmailMessage{
		To:      to,
		Subject: subject,
		Body:    textBody,
		HTML:    false,
	})
}

// DefaultEmailSender is the global email sender.
var DefaultEmailSender *EmailSender

// InitDefaultEmailSender initializes the default email sender.
func InitDefaultEmailSender(config EmailConfig) {
	DefaultEmailSender = NewEmailSender(config)
}

// SendEmail is a convenience function.
func SendEmail(msg EmailMessage) error {
	if DefaultEmailSender == nil {
		return fmt.Errorf("default email sender not initialized")
	}
	return DefaultEmailSender.Send(msg)
}

// SendHTMLEmail is a convenience function.
func SendHTMLEmail(to []string, subject, htmlBody string) error {
	if DefaultEmailSender == nil {
		return fmt.Errorf("default email sender not initialized")
	}
	return DefaultEmailSender.SendHTML(to, subject, htmlBody)
}

// SendTextEmail is a convenience function.
func SendTextEmail(to []string, subject, textBody string) error {
	if DefaultEmailSender == nil {
		return fmt.Errorf("default email sender not initialized")
	}
	return DefaultEmailSender.SendText(to, subject, textBody)
}