package password

import "testing"

func TestHashAndVerify(t *testing.T) {
	hashed, err := Hash("demo-password")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if hashed == "demo-password" {
		t.Fatal("Hash() returned plain text")
	}
	if !Verify(hashed, "demo-password") {
		t.Error("Verify(correct) = false, want true")
	}
	if Verify(hashed, "wrong-password") {
		t.Error("Verify(wrong) = true, want false")
	}
}
