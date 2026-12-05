package shield

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

func TestVerifyTOTPUsesRFC6238SHA1Vector(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).
		EncodeToString([]byte("12345678901234567890"))
	if !VerifyTOTP(secret, "287082", time.Unix(59, 0)) {
		t.Fatal("RFC 6238 timestamp 59 vector should verify")
	}
	if VerifyTOTP(secret, "287083", time.Unix(59, 0)) {
		t.Fatal("incorrect TOTP should not verify")
	}
}

func TestMatchingTOTPStepRejectsReplayedSteps(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).
		EncodeToString([]byte("12345678901234567890"))
	now := time.Unix(59, 0)
	step, ok := matchingTOTPStep(secret, "287082", now, 0)
	if !ok || step != 1 {
		t.Fatalf("expected step 1 to match, got step=%d ok=%v", step, ok)
	}
	if _, ok := matchingTOTPStep(secret, "287082", now, 1); ok {
		t.Fatal("the previously accepted TOTP step should be rejected")
	}
}

func TestNormalizeEmailHonorsUsersColumnLimit(t *testing.T) {
	email := strings.Repeat("a", 250) + "@example.test"
	if _, err := normalizeEmail(email); err == nil {
		t.Fatal("email larger than the users.email column should be rejected")
	}
}

func TestNormalizeDisplayNameLimitsUnicodeByCharacters(t *testing.T) {
	name := normalizeDisplayName(strings.Repeat("界", 300), "fallback@example.test")
	if got := len([]rune(name)); got != 255 {
		t.Fatalf("expected 255 display-name characters, got %d", got)
	}
}
