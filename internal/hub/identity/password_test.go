package identity

import "testing"

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "correct horse battery" {
		t.Fatal("密码被明文保存")
	}
	if !VerifyPassword(hash, "correct horse battery") {
		t.Fatal("正确密码验证失败")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Fatal("错误密码通过了验证")
	}
}

func TestHashesAreSalted(t *testing.T) {
	a, _ := HashPassword("same password value")
	b, _ := HashPassword("same password value")
	if a == b {
		t.Fatal("相同密码产生了相同哈希，salt 没有生效")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, hash := range []string{"", "plain", "$argon2id$v=19$m=1,t=1$bad"} {
		if VerifyPassword(hash, "whatever") {
			t.Fatalf("格式错误的哈希 %q 通过了验证", hash)
		}
	}
}
