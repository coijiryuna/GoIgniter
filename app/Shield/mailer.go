package shield

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
)

type Mailer interface {
	Send(to, subject, body string) error
}

type SMTPMailer struct {
	Config SMTPConfig
}

func (mailer SMTPMailer) Send(to, subject, body string) error {
	config := mailer.Config
	if strings.TrimSpace(config.Host) == "" || config.Port < 1 || config.Port > 65535 {
		return ErrEmailUnavailable
	}
	toAddress, err := mail.ParseAddress(to)
	if err != nil || strings.ContainsAny(to, "\r\n") {
		return errors.New("invalid email recipient")
	}
	fromAddress, err := mail.ParseAddress(config.From)
	if err != nil || strings.ContainsAny(config.From, "\r\n") {
		return errors.New("invalid SMTP sender")
	}
	if strings.ContainsAny(subject, "\r\n") {
		return errors.New("invalid email subject")
	}
	host := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	var auth smtp.Auth
	if config.Username != "" {
		auth = smtp.PlainAuth("", config.Username, config.Password, config.Host)
	}
	message := strings.Join([]string{
		"From: " + fromAddress.String(),
		"To: " + toAddress.String(),
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		body,
	}, "\r\n")
	if err := smtp.SendMail(host, auth, fromAddress.Address, []string{toAddress.Address}, []byte(message)); err != nil {
		return fmt.Errorf("send SMTP message: %w", err)
	}
	return nil
}

func (service *Service) mailer() Mailer {
	if service.Mailer != nil {
		return service.Mailer
	}
	return SMTPMailer{Config: service.Config.SMTP}
}

func (service *Service) SendVerificationEmail(email string) error {
	user, token, err := service.IssueEmailVerification(email)
	if err != nil || token == "" {
		return err
	}
	return service.SendVerificationToken(user, token)
}

func (service *Service) SendVerificationToken(user User, token string) error {
	link := service.Config.BaseURL + "/auth/verify?token=" + token
	return service.mailer().Send(user.Email, "Verify your email address",
		"Use this link to verify your email address:\n\n"+link+"\n\nThis link expires in "+service.emailVerificationTTL().String()+".")
}

func (service *Service) SendPasswordResetEmail(email string) error {
	user, token, err := service.IssuePasswordReset(email)
	if err != nil {
		return err
	}
	link := service.Config.BaseURL + "/auth/reset-password?token=" + token
	return service.mailer().Send(user.Email, "Reset your password",
		"Use this link to reset your password:\n\n"+link+"\n\nThis link expires in "+service.passwordResetTTL().String()+".")
}
