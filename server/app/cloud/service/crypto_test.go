package service

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// testMasterKey 16 字节测试主密钥。仅测试用，不含任何真实凭据。
var testMasterKey = []byte("0123456789abcdef")

// fakeAK / fakeSK 伪 AK/SK（Aliyun AK 形状），仅测试用，非真实凭据。
const (
	fakeAK = "LTAI5tFakeAccessKey001"
	fakeSK = "FakeSecretKeyForUnitTestsOnly9f8e7d"
)

// TestEncryptDecryptRoundTrip 加解密往返：密文不等于明文、不含明文片段，
// 解回与原文一致；密文格式为 base64(nonce|ciphertext)。
func TestEncryptDecryptRoundTrip(t *testing.T) {
	enc, err := NewEncryptor(testMasterKey)
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	for _, plain := range []string{fakeAK, fakeSK, "短", strings.Repeat("x", 512)} {
		cipherText, err := enc.Encrypt(plain)
		if err != nil {
			t.Fatalf("Encrypt: %v", err)
		}
		if cipherText == "" || cipherText == plain || strings.Contains(cipherText, plain) {
			t.Fatalf("密文为空、等于明文或含明文片段（明文长度 %d）", len(plain))
		}
		got, err := enc.Decrypt(cipherText)
		if err != nil {
			t.Fatalf("Decrypt: %v", err)
		}
		if got != plain {
			t.Fatalf("解密结果与明文不一致（明文长度 %d）", len(plain))
		}
		// 密文格式：base64(nonce|ciphertext)，解码后至少 nonce(12)+GCM tag(16) 字节。
		raw, err := base64.StdEncoding.DecodeString(cipherText)
		if err != nil {
			t.Fatalf("密文不是合法 base64: %v", err)
		}
		if len(raw) < 12+16 {
			t.Fatalf("密文解码后 %d 字节，不足 nonce+tag", len(raw))
		}
	}
}

// TestEncryptUsesRandomNonce nonce 随机：同一明文两次加密必须产生不同密文。
func TestEncryptUsesRandomNonce(t *testing.T) {
	enc, err := NewEncryptor(testMasterKey)
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	c1, err := enc.Encrypt(fakeAK)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	c2, err := enc.Encrypt(fakeAK)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if c1 == c2 {
		t.Fatal("同一明文两次加密产生相同密文：nonce 未随机化")
	}
}

// TestDecryptWrongKeyFails 换一把主密钥解密必须失败（GCM 认证）。
func TestDecryptWrongKeyFails(t *testing.T) {
	enc1, err := NewEncryptor(testMasterKey)
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	enc2, err := NewEncryptor([]byte("fedcba9876543210"))
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	cipherText, err := enc1.Encrypt(fakeSK)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := enc2.Decrypt(cipherText); err == nil {
		t.Fatal("用另一把主密钥解密成功了：GCM 认证未生效")
	}
}

// TestDecryptRejectsTamperedCipher 篡改一个字节的密文必须解密失败。
func TestDecryptRejectsTamperedCipher(t *testing.T) {
	enc, err := NewEncryptor(testMasterKey)
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	cipherText, err := enc.Encrypt(fakeAK)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0xff
	if _, err := enc.Decrypt(base64.StdEncoding.EncodeToString(raw)); err == nil {
		t.Fatal("被篡改的密文解密成功：GCM 认证未生效")
	}
}

// TestDecryptRejectsMalformedInput 非法输入必须报错而非 panic。
func TestDecryptRejectsMalformedInput(t *testing.T) {
	enc, err := NewEncryptor(testMasterKey)
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	for _, bad := range []string{
		"",                                        // 空
		"not-base64!!!",                           // 非 base64
		base64.StdEncoding.EncodeToString([]byte("short")), // 短于 nonce
	} {
		if _, err := enc.Decrypt(bad); err == nil {
			t.Fatalf("非法密文应报错（输入长度 %d）", len(bad))
		}
	}
}

// TestEncryptRejectsEmptyPlaintext 空明文必须报错：接口约定仅加密非空 AK/SK，
// 不允许空串被当成「合法密文」落库。
func TestEncryptRejectsEmptyPlaintext(t *testing.T) {
	enc, err := NewEncryptor(testMasterKey)
	if err != nil {
		t.Fatalf("NewEncryptor: %v", err)
	}
	if _, err := enc.Encrypt(""); err == nil {
		t.Fatal("空明文应报错")
	}
}

// TestNewEncryptorRejectsBadKeyLength 主密钥长度只接受 16/24/32 字节。
func TestNewEncryptorRejectsBadKeyLength(t *testing.T) {
	for _, n := range []int{0, 1, 15, 17, 31, 33, 64} {
		if _, err := NewEncryptor(bytes.Repeat([]byte("k"), n)); err == nil {
			t.Fatalf("主密钥长度 %d 应被拒绝", n)
		}
	}
	for _, n := range []int{16, 24, 32} {
		if _, err := NewEncryptor(bytes.Repeat([]byte("k"), n)); err != nil {
			t.Fatalf("主密钥长度 %d 应被接受: %v", n, err)
		}
	}
}

// TestAKMasterKeyMissingReportsSentinel 环境变量缺失返回哨兵错误 ErrMasterKeyMissing。
func TestAKMasterKeyMissingReportsSentinel(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", "")
	_, err := AKMasterKey()
	if !errors.Is(err, ErrMasterKeyMissing) {
		t.Fatalf("环境变量缺失应返回 ErrMasterKeyMissing，得到 %v", err)
	}
}

// TestAKMasterKeyReadsEnvEveryCall 每次调用都读环境变量（不缓存）：
// 运维热改 AK_MASTER_KEY 须即时生效。
func TestAKMasterKeyReadsEnvEveryCall(t *testing.T) {
	t.Setenv("AK_MASTER_KEY", string(testMasterKey))
	k1, err := AKMasterKey()
	if err != nil {
		t.Fatalf("AKMasterKey: %v", err)
	}
	t.Setenv("AK_MASTER_KEY", "0123456789abcdef01234567") // 24 字节
	k2, err := AKMasterKey()
	if err != nil {
		t.Fatalf("AKMasterKey: %v", err)
	}
	if bytes.Equal(k1, k2) {
		t.Fatal("AKMasterKey 应每次读环境变量，不缓存")
	}
}
