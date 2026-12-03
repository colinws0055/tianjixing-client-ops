// Package service 云账号业务层（PRD F12）：AES-GCM 加密落库、脱敏查询、软删。
package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
)

// ErrMasterKeyMissing 主密钥环境变量 AK_MASTER_KEY 缺失的哨兵错误。
var ErrMasterKeyMissing = errors.New("AK 主密钥未配置（环境变量 AK_MASTER_KEY）")

// gcmNonceSize GCM 标准 nonce 长度（12 字节），密文格式 base64(nonce|ciphertext)。
const gcmNonceSize = 12

// masterKeyEnv 主密钥环境变量名。
const masterKeyEnv = "AK_MASTER_KEY"

// Encryptor AES-GCM 加密器（Go 标准库，无第三方依赖）。Seal/Open 无内部
// 状态，可并发使用；每次请求经 NewEncryptor 新建实例。
type Encryptor struct {
	gcm cipher.AEAD
}

// NewEncryptor 用 raw 主密钥构造加密器，长度必须为 16/24/32 字节
//（AES-128/192/256）。错误信息只含长度，不含密钥内容。
func NewEncryptor(masterKey []byte) (*Encryptor, error) {
	switch len(masterKey) {
	case 16, 24, 32:
	default:
		return nil, fmt.Errorf("主密钥长度 %d 字节不合法，须为 16/24/32 字节", len(masterKey))
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, fmt.Errorf("初始化 AES: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM: %w", err)
	}
	return &Encryptor{gcm: gcm}, nil
}

// AKMasterKey 读主密钥。每次调用都从环境变量取值、不缓存——运维热改
// AK_MASTER_KEY 无需重启进程即生效。
//
// 值按 raw 字节使用（不做任何解码或 trim：改写密钥等于换锁）。
// 缺失返回 ErrMasterKeyMissing；长度是否合法由 NewEncryptor 校验。
func AKMasterKey() ([]byte, error) {
	raw := os.Getenv(masterKeyEnv)
	if raw == "" {
		return nil, ErrMasterKeyMissing
	}
	return []byte(raw), nil
}

// Encrypt 加密明文，返回 base64(nonce|ciphertext)。nonce 每次 12 字节
// 随机——同一明文两次加密产生不同密文。
//
// 错误信息不含明文与密文内容。空明文报错：调用方约定只对非空 AK/SK 加密，
// 空串不应产生「看似合法」的密文。
func (e *Encryptor) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", errors.New("加密明文为空")
	}
	nonce := make([]byte, gcmNonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("生成随机 nonce: %w", err)
	}
	sealed := e.gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 解密 base64(nonce|ciphertext)。
//
// 认证失败（密钥不匹配/密文被篡改）、base64 非法、长度不足都报错；
// 错误信息不含密文与解出内容。
func (e *Encryptor) Decrypt(s string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", errors.New("密文不是合法 base64")
	}
	if len(raw) < gcmNonceSize+e.gcm.Overhead() {
		return "", errors.New("密文长度不合法")
	}
	nonce, cipherText := raw[:gcmNonceSize], raw[gcmNonceSize:]
	plain, err := e.gcm.Open(nil, nonce, cipherText, nil)
	if err != nil {
		return "", errors.New("密文解密失败（密钥不匹配或数据损坏）")
	}
	return string(plain), nil
}
