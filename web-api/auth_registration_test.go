package main

import "testing"

func TestRegistrationValidation(t *testing.T) {
	for _, email := range []string{"a@example.test", "firstname.lastname+tag@example.com"} {
		if !validRegistrationEmail(email) {
			t.Fatalf("invalid email %s", email)
		}
	}
	for _, email := range []string{"x", "a@localhost", "Name <a@example.com>", "a@example.com\r\nBcc:x@example.com"} {
		if validRegistrationEmail(email) {
			t.Fatalf("accepted email %q", email)
		}
	}
	for _, password := range []string{"short", "password1!", "PASSWORD1!", "Password!", "Password1"} {
		if validRegistrationPassword(password) {
			t.Fatal("weak password accepted")
		}
	}
	if !validRegistrationPassword("Password123!") || !validRegistrationName("Ál") || validRegistrationName("A") {
		t.Fatal("invalid registration validation")
	}
}
