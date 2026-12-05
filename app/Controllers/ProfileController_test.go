package controllers

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestValidAvatarFilename(t *testing.T) {
	if !validAvatarFilename("0123456789abcdef0123456789abcdef.png") {
		t.Fatal("generated PNG filename should be accepted")
	}

	for _, filename := range []string{
		"../../0123456789abcdef0123456789abcdef.png",
		"0123456789abcdef0123456789abcdef.svg",
		"0123456789ABCDEF0123456789ABCDEF.jpg",
		"0123456789abcdef0123456789abcdef.jpg/extra",
	} {
		if validAvatarFilename(filename) {
			t.Errorf("unsafe avatar filename should be rejected: %q", filename)
		}
	}

}

func TestValidateAvatarImageChecksFormatAndDimensions(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	defaultPolicy := (&ProfileController{}).avatarPolicy()
	if err := validateAvatarImage(bytes.NewReader(encoded.Bytes()), defaultPolicy); err != nil {
		t.Fatalf("valid PNG should be accepted: %v", err)
	}
	if err := validateAvatarImage(bytes.NewReader([]byte("not an image")), defaultPolicy); err == nil {
		t.Fatal("invalid image data should be rejected")
	}
	var oversizedDimensions bytes.Buffer
	if err := png.Encode(&oversizedDimensions, image.NewRGBA(image.Rect(0, 0, 4097, 1))); err != nil {
		t.Fatal(err)
	}
	if err := validateAvatarImage(bytes.NewReader(oversizedDimensions.Bytes()), defaultPolicy); err == nil {
		t.Fatal("image dimensions above the limit should be rejected")
	}

	restrictedPolicy := defaultPolicy
	restrictedPolicy.AllowedMIMETypes = []string{"image/jpeg"}
	if err := validateAvatarImage(bytes.NewReader(encoded.Bytes()), restrictedPolicy); err == nil {
		t.Fatal("image format outside the configured allowlist should be rejected")
	}

	restrictedPolicy = defaultPolicy
	restrictedPolicy.MaxWidth = 1
	if err := validateAvatarImage(bytes.NewReader(encoded.Bytes()), restrictedPolicy); err != nil {
		t.Fatalf("image at the configured width limit should be accepted: %v", err)
	}
	restrictedPolicy.MaxPixels = 1
	var twoPixels bytes.Buffer
	if err := png.Encode(&twoPixels, image.NewRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	if err := validateAvatarImage(bytes.NewReader(twoPixels.Bytes()), restrictedPolicy); err == nil {
		t.Fatal("image above the configured pixel limit should be rejected")
	}
}
