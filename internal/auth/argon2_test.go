package auth

import "testing"

func TestArgon2HashVerify(t *testing.T) {
	hash, err := Hash("test-password")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := Verify("test-password", hash)
	if err != nil || !ok {
		t.Fatalf("valid password rejected: ok=%v err=%v", ok, err)
	}
	ok, err = Verify("wrong-password", hash)
	if err != nil || ok {
		t.Fatalf("invalid password accepted: ok=%v err=%v", ok, err)
	}
}
